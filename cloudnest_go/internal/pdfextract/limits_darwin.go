//go:build darwin

package pdfextract

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// Darwin does not enforce a usable RLIMIT_AS for this process. Sample RSS and
// kill on excess instead. This is a watchdog threshold, NOT a hard RSS ceiling:
// allocation can overshoot between observations. Linux uses hard RLIMIT_AS.
func toolCommand(ctx context.Context, path string, _ []string, mode string, page int) (*exec.Cmd, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, ErrUnavailable
	}
	return exec.CommandContext(ctx, self, helperFlag, path, mode, strconv.Itoa(page)), nil
}

func execTool(path string, argv, env []string) error {
	for _, limit := range []struct {
		resource int
		value    uint64
	}{{unix.RLIMIT_CPU, 15}, {unix.RLIMIT_NOFILE, 64}, {unix.RLIMIT_CORE, 0}, {unix.RLIMIT_FSIZE, 0}} {
		var old unix.Rlimit
		if err := unix.Getrlimit(limit.resource, &old); err != nil {
			return err
		}
		value := min(limit.value, old.Cur, old.Max)
		if err := unix.Setrlimit(limit.resource, &unix.Rlimit{Cur: value, Max: value}); err != nil {
			return err
		}
	}
	return unix.Exec(path, argv, env)
}
func monitorMemory(ctx context.Context, pid int, cancel context.CancelFunc) error {
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			probe, end := context.WithTimeout(ctx, time.Second)
			cmd := exec.CommandContext(probe, "/bin/ps", "-o", "rss=", "-p", strconv.Itoa(pid))
			cmd.Env = []string{"LC_ALL=C"}
			data, err := cmd.Output()
			end()
			if ctx.Err() != nil {
				return nil
			}
			// Exit between observation and ps is expected. A monitor failure is handled
			// conservatively; successful parse output is never published after it.
			if err != nil {
				var exited *exec.ExitError
				if errors.As(err, &exited) && exited.ExitCode() == 1 {
					return nil
				}
				cancel()
				return ErrLimit
			}
			rss, err := strconv.ParseUint(strings.TrimSpace(string(data)), 10, 64)
			if err != nil || rss > memoryLimit/1024 {
				cancel()
				return ErrLimit
			}
		}
	}
}
