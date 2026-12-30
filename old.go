package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Older servers, such as Ubuntu 20.04 and Amazon Linux 2, use version 1 of
// cgroups. It has the same numbers in files with other names, and the limits
// and the CPU use can be in two separate folders.

// findTop returns the folder that holds all groups.
func findTop() (string, error) {
	top := "/sys/fs/cgroup"
	if exists(top + "/cgroup.controllers") {
		return top, nil // version 2
	}
	// On version 1, "cpu" is often a link to "cpu,cpuacct". Follow it,
	// because WalkDir doesn't.
	top, err := filepath.EvalSymlinks(top + "/cpu")
	if err != nil {
		return "", fmt.Errorf("no CPU groups here, this needs Linux: %w", err)
	}
	return top, nil
}

// isMachine tells if a folder is the whole machine and not an app. Inside a
// container it's false for the top folder, because that is the container.
func isMachine(folder string) bool {
	if exists(filepath.Join(folder, "cpu.cfs_quota_us")) { // version 1
		return exists(filepath.Join(folder, "release_agent"))
	}
	return !exists(filepath.Join(folder, "cgroup.type"))
}

// readOldLimit does the same as readLimit. No limit is written as -1.
func readOldLimit(group string) (float64, error) {
	quota, err := readNumber(filepath.Join(group, "cpu.cfs_quota_us"))
	if os.IsNotExist(err) {
		return 0, nil // CPU limits aren't switched on for this group
	}
	if err != nil {
		return 0, err
	}
	if quota < 0 {
		return 0, nil
	}
	period, err := readNumber(filepath.Join(group, "cpu.cfs_period_us"))
	if err != nil {
		return 0, err
	}
	return float64(quota) / float64(period), nil
}

// readOldUsage returns the CPU time used, in microseconds. The file has it in
// nanoseconds, and is in the same folder or under "cpuacct".
func readOldUsage(group string) (int64, error) {
	usage, err := readNumber(filepath.Join(group, "cpuacct.usage"))
	if os.IsNotExist(err) {
		group = strings.Replace(group, "/cgroup/cpu", "/cgroup/cpuacct", 1)
		usage, err = readNumber(filepath.Join(group, "cpuacct.usage"))
	}
	return usage / 1000, err
}

func readNumber(file string) (int64, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
}
