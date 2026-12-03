#!/usr/bin/env python3
"""Protocol and credential-file guards; real TLS/SQL cases live in integration."""
import importlib.util
import io
import json
import os
from pathlib import Path
import tempfile
import unittest

SOURCE = Path(__file__).resolve().parents[2] / 'scripts/monitor-cloudnest.py'
SPEC = importlib.util.spec_from_file_location('cloudnest_monitor', SOURCE)
MONITOR = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(MONITOR)


class MonitorGuards(unittest.TestCase):
    def test_origin_rejects_credentials_redirect_bases_and_controls(self):
        for value in ['http://example.test', 'https://user:secret@example.test',
                      'https://example.test/path', 'https://example.test?secret=1',
                      'https://example.test#fragment', 'https://example.test:99999',
                      'https://bad\nhost.test', 'https://bad host.test']:
            with self.subTest(value=value), self.assertRaises(ValueError):
                MONITOR.origin(value)
        self.assertEqual(MONITOR.origin(' https://example.test/ '), 'https://example.test')

    def test_private_regular_token_file_and_no_header_injection(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / 'session'
            path.write_text('fixture.jwt.token\n')
            path.chmod(0o600)
            self.assertEqual(MONITOR.read_token(path), 'fixture.jwt.token')
            path.chmod(0o644)
            with self.assertRaises(ValueError):
                MONITOR.read_token(path)
            path.chmod(0o600)
            for content in ['', 'a\r\nInjected: secret', 'x' * 16385, 'non-ascii-\N{SNOWMAN}']:
                path.write_text(content)
                with self.assertRaises((ValueError, UnicodeError)):
                    MONITOR.read_token(path)
            link = Path(directory) / 'link'
            link.symlink_to(path)
            with self.assertRaises(OSError):
                MONITOR.read_token(link)
            fifo = Path(directory) / 'fifo'
            os.mkfifo(fifo, 0o600)
            with self.assertRaises(ValueError):
                MONITOR.read_token(fifo)

    def test_consecutive_failures_deduplicate_and_resolve(self):
        alerts = MONITOR.Alerts(2)
        self.assertIsNone(alerts.update('ready', False))
        self.assertIsNone(alerts.update('ready', True))
        self.assertIsNone(alerts.update('ready', False))
        self.assertEqual(alerts.update('ready', False), {'component': 'ready', 'state': 'firing'})
        for _ in range(100):
            self.assertIsNone(alerts.update('ready', False))
        self.assertEqual(alerts.update('ready', True), {'component': 'ready', 'state': 'resolved'})
        self.assertIsNone(alerts.update('ready', True))

    def test_invalid_or_oversized_json_never_reaches_alert_logic(self):
        class Response(io.BytesIO):
            status = 200
        class Opener:
            def __init__(self, body): self.body = body
            def open(self, request, timeout): return Response(self.body)
        for body in [b'{"status":"ready","status":"private"}', b'[]',
                     b'{"version":NaN}', b'{"status":"private"}', b'x' * 16385]:
            state, value = MONITOR.fetch(Opener(body), 'https://example.test/readyz', 1,
                                         expected_status='ready')
            self.assertFalse(state['ok'])
            self.assertIsNone(value)
            self.assertNotIn('private', json.dumps(state))
        fields = {'http': {}, 'mysql': {}, 'redis': {}, 'runtime': {}}
        with self.assertRaises(ValueError):
            MONITOR.measurements(fields)


if __name__ == '__main__':
    unittest.main()
