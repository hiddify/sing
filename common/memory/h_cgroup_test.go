package memory

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestH_CgroupReclaimable(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip()
	}
	for content, want := range map[string]uint64{
		"anon 5\nfile 900\ninactive_file 700\nactive_file 200\n": 700,
		"cache 9\ninactive_file 1\ntotal_inactive_file 800\n":    800,
		"anon 5\n":          0,
		"inactive_file x\n": 0,
	} {
		path := filepath.Join(t.TempDir(), "memory.stat")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := cgroupReclaimable(path); got != want {
			t.Fatalf("%q: %d, not %d", content, got, want)
		}
	}
	if got := cgroupReclaimable("/does/not/exist"); got != 0 {
		t.Fatal(got)
	}
}
