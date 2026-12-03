package pdfextract

import (
	"errors"
	"strings"
)

// Keep the public error message and errors.Is contract unchanged. These fields
// contain only code-owned stages and numeric process metadata, never stderr,
// tool paths, source names or PDF contents. Tests can inspect a failed native
// stage without exposing documents through application error/log responses.
type toolFailure struct {
	cause                    error
	Stage                    string
	ExitCode, Signal         int
	StdoutBytes, StderrBytes int
	RuntimeMemoryMarker      bool
}

func (e *toolFailure) Error() string { return e.cause.Error() }
func (e *toolFailure) Unwrap() error { return e.cause }

func invalidStage(stage string) error {
	return &toolFailure{cause: ErrInvalid, Stage: stage}
}

func allocationMarker(stderr []byte) bool {
	// Diagnostic only: never change acceptance, retry or resource policies from
	// text emitted by a parser handling an untrusted document.
	text := string(stderr)
	return strings.Contains(text, "runtime: out of memory") ||
		strings.Contains(text, "runtime: cannot allocate memory") ||
		strings.Contains(text, "ThreadSanitizer: out of memory") ||
		strings.Contains(text, "ThreadSanitizer: failed to allocate") ||
		strings.Contains(text, "ThreadSanitizer: unexpected memory mapping") ||
		strings.Contains(text, "ThreadSanitizer: failed to mmap")
}

func diagnostic(err error) *toolFailure {
	var failure *toolFailure
	if errors.As(err, &failure) {
		return failure
	}
	return nil
}
