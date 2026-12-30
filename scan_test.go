package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// write makes a small copy of a cgroup folder, with one line in each file.
func write(t *testing.T, folder string, files map[string]string) {
	t.Helper()
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(text+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Version 1: the limit and the CPU use are in two folders.
func TestOlderServer(t *testing.T) {
	top := filepath.Join(t.TempDir(), "cgroup")
	write(t, top+"/cpu", map[string]string{"cpu.cfs_quota_us": "-1", "release_agent": "", "cgroup.procs": "1"})
	write(t, top+"/cpu/web", map[string]string{"cpu.cfs_quota_us": "50000", "cpu.cfs_period_us": "100000",
		"cpu.stat": "nr_periods 100\nnr_throttled 33\nthrottled_time 5000", "cgroup.procs": "7"})
	write(t, top+"/cpuacct/web", map[string]string{"cpuacct.usage": "2000000000"})

	groups, err := findGroups(top + "/cpu")
	if err != nil || !slices.Equal(groups, []string{top + "/cpu/web"}) {
		t.Fatalf("groups = %v, error = %v, want only web", groups, err)
	}
	if limit, err := readLimit(groups[0]); limit != 0.5 || err != nil {
		t.Errorf("limit = %v, error = %v, want 0.5", limit, err)
	}
	stat, err := readStat(groups[0])
	if err != nil || stat["usage_usec"] != 2_000_000 || stat["nr_throttled"] != 33 {
		t.Errorf("stat = %v, error = %v", stat, err)
	}
}

// Kubernetes sets the limit of a container on its pod as well.
func TestPodIsShownOnce(t *testing.T) {
	top := t.TempDir()
	limited := map[string]string{"cgroup.type": "domain", "cpu.max": "50000 100000"}
	unlimited := map[string]string{"cgroup.type": "domain", "cpu.max": "max 100000", "cgroup.procs": "7"}

	one := filepath.Join(top, "kubepods-pod0a1b2c3d_1111_2222_3333_444455556666.slice")
	write(t, one, limited)
	write(t, one+"/app", map[string]string{"cgroup.type": "domain", "cpu.max": "50000 100000", "cgroup.procs": "7"})

	two := filepath.Join(top, "kubepods-pod99999999_1111_2222_3333_444455556666.slice")
	write(t, two, limited) // here only the pod has a limit, so we need its row
	write(t, two+"/app", unlimited)

	groups, err := findGroups(top)
	want := []string{one + "/app", two, two + "/app"}
	if err != nil || !slices.Equal(groups, want) {
		t.Errorf("error = %v\n got %v\nwant %v", err, groups, want)
	}
}
