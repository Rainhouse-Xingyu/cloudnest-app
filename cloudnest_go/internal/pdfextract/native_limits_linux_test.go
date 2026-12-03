//go:build linux

package pdfextract

import (
	"strings"
	"testing"
)

// Exercise the actual kernel cap without committing hundreds of MiB of RAM:
// mmap only requests anonymous virtual address space and must fail under AS.
func TestLinuxPDFNativeAddressSpaceAndPinnedDescriptor(t *testing.T) {
	dir := toolScript(t, `exec /usr/bin/python3 -c '
import mmap, os, resource
assert os.read(3, 5) == b"%PDF-"
soft, hard = resource.getrlimit(resource.RLIMIT_AS)
assert 0 < soft <= 768 * 1024 * 1024 and soft == hard
try:
    mapping = mmap.mmap(-1, 832 * 1024 * 1024, flags=mmap.MAP_PRIVATE | mmap.MAP_ANONYMOUS)
except (OSError, MemoryError):
    print("bounded")
else:
    mapping.close()
    print("unbounded")
'
`)
	out, err := run(t.Context(), dir, fixture(t, "migration.pdf"), "info", 0, 1024)
	if err != nil || strings.TrimSpace(string(out)) != "bounded" {
		t.Fatalf("native address-space cap or FD forwarding failed: %v diagnostic=%#v", err, diagnostic(err))
	}
}
