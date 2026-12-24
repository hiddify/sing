package memory

import (
	"bufio"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

var pageSize = uint64(os.Getpagesize())

func totalNative() uint64 {
	fd, err := os.Open("/proc/self/statm")
	if err != nil {
		return 0
	}
	defer fd.Close()
	var buf [128]byte
	n, _ := fd.Read(buf[:])
	if n == 0 {
		return 0
	}
	i := 0
	for i < n && buf[i] != ' ' {
		i++
	}
	i++
	var rss uint64
	for i < n && buf[i] >= '0' && buf[i] <= '9' {
		rss = rss*10 + uint64(buf[i]-'0')
		i++
	}
	return rss * pageSize
}

func totalAvailable() bool {
	fd, err := os.Open("/proc/self/statm")
	if err != nil {
		return false
	}
	defer fd.Close()
	var buf [1]byte
	n, _ := fd.Read(buf[:])
	return n > 0
}

func availableNative() uint64 {
	available, ok := cgroupAvailable()
	system := procMeminfo("MemAvailable:")         //H
	if ok && (system == 0 || available < system) { //H: a container may be allowed more than the device has free
		return available
	}
	return system //H
}

func availableAvailable() bool {
	_, ok := cgroupAvailable()
	if ok {
		return true
	}
	fd, err := os.Open("/proc/meminfo")
	if err != nil {
		return false
	}
	fd.Close()
	return true
}

func limitNative() uint64 {
	total := procMeminfo("MemTotal:")
	limit, _, found := cgroupLimit()
	if found && (total == 0 || limit < total) {
		return limit
	}
	return total
}

func limitAvailable() bool {
	return limitNative() != 0
}

// hNoLimit is from where on a limit is none: version 1 writes the largest number of whole pages, which was
// taken for 8 EiB of free memory. //H
const hNoLimit = 1 << 60

var hCgroupRoot = "/sys/fs/cgroup" // for the tests //H

func cgroupLimit() (uint64, string, bool) {
	limit, err := readCgroupUint(hCgroupRoot + "/memory.max") //H
	if err == nil && limit != math.MaxUint64 {
		return limit, hCgroupRoot + "/memory.current", true //H
	}
	limit, err = readCgroupUint(hCgroupRoot + "/memory/memory.limit_in_bytes") //H
	if err == nil && limit < hNoLimit {                                        //H
		return limit, hCgroupRoot + "/memory/memory.usage_in_bytes", true //H
	}
	return 0, "", false
}

func cgroupAvailable() (uint64, bool) {
	limit, usagePath, found := cgroupLimit()
	if !found {
		return 0, false
	}
	usage, err := readCgroupUint(usagePath)
	usage -= min(usage, cgroupReclaimable(filepath.Join(filepath.Dir(usagePath), "memory.stat"))) //H
	if err == nil && limit > usage {
		return limit - usage, true
	}
	return 0, true
}

// cgroupReclaimable is the cache of files that were not used lately. It counts as used, but the kernel
// drops it as soon as memory is needed: without this a container that read enough files had none free. //H
func cgroupReclaimable(path string) uint64 {
	content, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	var own uint64
	for line := range strings.Lines(string(content)) {
		name, text, _ := strings.Cut(strings.TrimSpace(line), " ")
		if name != "inactive_file" && name != "total_inactive_file" {
			continue
		}
		value, err := strconv.ParseUint(text, 10, 64)
		if err != nil {
			continue
		}
		if name == "total_inactive_file" { // cgroup v1: with the groups below, as its usage
			return value
		}
		own = value
	}
	return own
}

func readCgroupUint(path string) (uint64, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	text := strings.TrimSpace(string(content))
	if text == "max" {
		return math.MaxUint64, nil
	}
	return strconv.ParseUint(text, 10, 64)
}

func procMeminfo(field string) uint64 {
	file, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, field) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return 0
		}
		value, parseErr := strconv.ParseUint(fields[1], 10, 64)
		if parseErr != nil {
			return 0
		}
		return value * 1024
	}
	return 0
}
