//go:build linux

package pdfextract

import (
	"context"
	"os"
	"os/exec"
	"strconv"

	"golang.org/x/sys/unix"
)

const prlimitPath = "/usr/bin/prlimit"

// Never put a Go runtime (particularly a race-instrumented one) under the
// parser's RLIMIT_AS before it calls Exec: syscall.Exec still allocates argv
// and env storage. A native launcher applies the same caps after Go is gone.
func nativeToolArgs(path string, argv []string) ([]string, error) {
	st, err := os.Stat(prlimitPath)
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0111 == 0 {
		return nil, ErrUnavailable
	}
	args := []string{}
	for _, limit := range []struct {
		name     string
		resource int
		value    uint64
	}{{"cpu", unix.RLIMIT_CPU, 15}, {"nofile", unix.RLIMIT_NOFILE, 64}, {"core", unix.RLIMIT_CORE, 0}, {"fsize", unix.RLIMIT_FSIZE, 0}, {"as", unix.RLIMIT_AS, memoryLimit}} {
		var old unix.Rlimit
		if unix.Getrlimit(limit.resource, &old) != nil {
			return nil, ErrUnavailable
		}
		// Honor an inherited tighter soft cap as well as its hard ceiling.
		value := strconv.FormatUint(min(limit.value, old.Cur, old.Max), 10)
		args = append(args, "--"+limit.name+"="+value+":"+value)
	}
	return append(args, append([]string{"--", path}, argv[1:]...)...), nil
}

func toolCommand(ctx context.Context, path string, argv []string, _ string, _ int) (*exec.Cmd, error) {
	args, err := nativeToolArgs(path, argv)
	if err != nil {
		return nil, err
	}
	return exec.CommandContext(ctx, prlimitPath, args...), nil
}

func execTool(path string, argv, env []string) error {
	args, err := nativeToolArgs(path, argv)
	if err != nil {
		return err
	}
	return unix.Exec(prlimitPath, append([]string{"prlimit"}, args...), env)
}
func monitorMemory(ctx context.Context, pid int, cancel context.CancelFunc) error {
	<-ctx.Done()
	return nil
}
