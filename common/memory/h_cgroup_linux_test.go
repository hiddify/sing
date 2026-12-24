package memory

import (
	"os"
	"path/filepath"
	"testing"
)

// Without a limit, or with more of it left than the device has free, what is free is the device's.
func TestH_CgroupAvailable(t *testing.T) {
	system := procMeminfo("MemAvailable:")
	if system == 0 {
		t.Skip("no /proc/meminfo")
	}
	defer func(root string) { hCgroupRoot = root }(hCgroupRoot)
	for _, test := range []struct {
		name, limitFile, usageFile, limit string
		system                            bool
		want                              uint64
	}{
		{name: "v1 without a limit", limitFile: "memory/memory.limit_in_bytes", usageFile: "memory/memory.usage_in_bytes", limit: "9223372036854771712", system: true},
		{name: "v1", limitFile: "memory/memory.limit_in_bytes", usageFile: "memory/memory.usage_in_bytes", limit: "3000000", want: 2000000},
		{name: "v2 without a limit", limitFile: "memory.max", usageFile: "memory.current", limit: "max", system: true},
		{name: "v2", limitFile: "memory.max", usageFile: "memory.current", limit: "3000000", want: 2000000},
		{name: "more than there is", limitFile: "memory.max", usageFile: "memory.current", limit: "1000000000000000", system: true},
	} {
		hCgroupRoot = t.TempDir()
		for file, content := range map[string]string{test.limitFile: test.limit, test.usageFile: "1000000"} {
			path := filepath.Join(hCgroupRoot, file)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		got := availableNative()
		if test.system {
			if got == 0 || got > 2*system {
				t.Errorf("%s: %d free, the device has %d", test.name, got, system)
			}
		} else if got != test.want {
			t.Errorf("%s: %d free, want %d", test.name, got, test.want)
		}
	}
}
