#!/usr/bin/env python3
"""Read-only TLS health/runtime monitor; emits bounded JSON, never credentials."""
import argparse
import http.client
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import ssl
import stat
import sys
import time
import urllib.error
import urllib.parse
import urllib.request


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, request, fp, code, message, headers, new_url):
        return None


def origin(value):
    value = value.strip()
    if any(ord(char) < 33 or ord(char) == 127 for char in value):
        raise ValueError('invalid origin characters')
    parsed = urllib.parse.urlsplit(value)
    if (parsed.scheme != 'https' or not parsed.hostname or parsed.username is not None
            or parsed.password is not None or parsed.path not in ('', '/')
            or parsed.query or parsed.fragment):
        raise ValueError('a credential-free HTTPS origin is required')
    _ = parsed.port
    return urllib.parse.urlunsplit(('https', parsed.netloc, '', '', ''))


def read_token(path):
    descriptor = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    try:
        info = os.fstat(descriptor)
        if (not stat.S_ISREG(info.st_mode) or info.st_mode & 0o077
                or info.st_uid != os.geteuid()):
            raise ValueError('private owned regular token file required')
        data = os.read(descriptor, 16385)
    finally:
        os.close(descriptor)
    token = data.decode('ascii').strip()
    allowed = 'abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_.'
    if not token or len(data) > 16384 or any(char not in allowed for char in token):
        raise ValueError('invalid token file')
    return token


def unique_object(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ValueError('duplicate response key')
        result[key] = value
    return result


def reject_constant(_):
    raise ValueError('non-finite response number')


def fetch(opener, address, timeout, token=None, expected_status=None):
    request = urllib.request.Request(address, headers={'Accept': 'application/json'})
    if token:
        request.add_header('Authorization', 'Bearer ' + token)
    try:
        with opener.open(request, timeout=timeout) as response:
            if response.status != 200:
                return {'ok': False, 'status': response.status, 'error': 'http'}, None
            body = response.read(16385)
        if len(body) > 16384:
            raise ValueError('response too large')
        value = json.loads(body, object_pairs_hook=unique_object, parse_constant=reject_constant)
        if not isinstance(value, dict):
            raise ValueError('invalid response')
        if expected_status is not None:
            if value.get('status') != expected_status:
                raise ValueError('invalid health status')
        elif type(value.get('version')) is not int or value['version'] != 1 or not all(isinstance(value.get(key), dict) for key in ('http', 'mysql', 'redis', 'runtime')):
            raise ValueError('invalid metrics contract')
        return {'ok': True, 'status': 200}, value
    except urllib.error.HTTPError as error:
        status = error.code
        error.close()
        return {'ok': False, 'status': status, 'error': 'http'}, None
    except (OSError, urllib.error.URLError, TimeoutError, http.client.HTTPException):
        return {'ok': False, 'error': 'network'}, None
    except (ValueError, UnicodeError):
        return {'ok': False, 'error': 'invalid_response'}, None


class Alerts:
    def __init__(self, failures):
        self.threshold = failures
        self.counts = {}
        self.active = set()

    def update(self, component, healthy):
        if healthy:
            self.counts[component] = 0
            if component in self.active:
                self.active.remove(component)
                return {'component': component, 'state': 'resolved'}
        else:
            self.counts[component] = min(self.threshold, self.counts.get(component, 0) + 1)
            if self.counts[component] == self.threshold and component not in self.active:
                self.active.add(component)
                return {'component': component, 'state': 'firing'}
        return None


def measurements(value):
    fields = {'http_completed_requests': ('http', 'completed_requests'),
              'http_in_flight': ('http', 'in_flight'),
              'http_aborted_handlers': ('http', 'aborted_handlers'),
              'mysql_max_open': ('mysql', 'max_open_connections'),
              'mysql_in_use': ('mysql', 'in_use'),
              'mysql_wait_count': ('mysql', 'wait_count'),
              'redis_pending_requests': ('redis', 'pending_requests'),
              'go_heap_objects_bytes': ('runtime', 'heap_objects_bytes'),
              'go_goroutines': ('runtime', 'goroutines')}
    result = {}
    for target, (group, key) in fields.items():
        number = value[group].get(key)
        if type(number) is not int or not 0 <= number <= 2**64 - 1:
            raise ValueError('invalid metrics number')
        result[target] = number
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('server')
    parser.add_argument('--ca-file', type=Path)
    parser.add_argument('--metrics-token-file', type=Path)
    parser.add_argument('--interval', type=float, default=2)
    parser.add_argument('--timeout', type=float, default=1.5)
    parser.add_argument('--failures', type=int, default=3)
    parser.add_argument('--mysql-utilization', type=float, default=0.9, help='Pool utilization alert threshold when metrics are enabled')
    parser.add_argument('--heap-limit-bytes', type=int, default=0, help='0 disables the Go heap alert; excludes other processes and RSS')
    parser.add_argument('--count', type=int, default=0, help='0 observes until Ctrl-C')
    arguments = parser.parse_args()
    if not (0.2 <= arguments.interval <= 3600 and 0.1 <= arguments.timeout <= 30
            and 1 <= arguments.failures <= 100 and 0 <= arguments.count <= 1000000
            and 0 < arguments.mysql_utilization <= 1 and 0 <= arguments.heap_limit_bytes <= 2**64 - 1):
        parser.error('invalid observation limits')
    if arguments.heap_limit_bytes and not arguments.metrics_token_file:
        parser.error('heap alerts require a metrics token file')
    try:
        base = origin(arguments.server)
        token = read_token(arguments.metrics_token_file) if arguments.metrics_token_file else None
        context = ssl.create_default_context(cafile=arguments.ca_file)
    except (OSError, ValueError, UnicodeError):
        print('Invalid origin, TLS trust or private token file.', file=sys.stderr)
        return 2
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), urllib.request.HTTPSHandler(context=context), NoRedirect())
    alerts = Alerts(arguments.failures)
    healthy = False
    index = 0
    while arguments.count == 0 or index < arguments.count:
        states = {}
        states['health'], _ = fetch(opener, base + '/healthz', arguments.timeout, expected_status='alive')
        states['ready'], _ = fetch(opener, base + '/readyz', arguments.timeout, expected_status='ready')
        values = None
        if token:
            states['metrics'], snapshot = fetch(opener, base + '/api/admin/metrics', arguments.timeout, token=token)
            if snapshot is not None:
                try:
                    values = measurements(snapshot)
                except ValueError:
                    states['metrics'] = {'ok': False, 'error': 'invalid_response'}
        conditions = {component: state['ok'] for component, state in states.items()}
        if values is not None:
            maximum = values['mysql_max_open']
            conditions['mysql_pool'] = maximum == 0 or values['mysql_in_use'] / maximum < arguments.mysql_utilization
            if arguments.heap_limit_bytes:
                conditions['go_heap'] = values['go_heap_objects_bytes'] <= arguments.heap_limit_bytes
        changes = [change for component, okay in conditions.items() if (change := alerts.update(component, okay)) is not None]
        healthy = all(conditions.values())
        print(json.dumps({'version': 1, 'event': 'cloudnest_monitor',
                          'time_utc': datetime.now(timezone.utc).isoformat(), 'states': states,
                          'measurements': values, 'alerts': changes, 'active_alerts': sorted(alerts.active)}, separators=(',', ':')), flush=True)
        index += 1
        if arguments.count == 0 or index < arguments.count:
            time.sleep(arguments.interval)
    return 0 if healthy else 1


if __name__ == '__main__':
    try:
        sys.exit(main())
    except KeyboardInterrupt:
        sys.exit(130)
