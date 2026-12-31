package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"text/tabwriter"
	"time"
)

// App is one group and what we found out about it.
type App struct {
	Folder string
	Limit  float64
	Rates  Rates
	Cause  string
	Fix    string
}

// findGroups returns the folder of every group that has processes or a limit.
func findGroups(top string) ([]string, error) {
	var groups []string
	err := filepath.WalkDir(top, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if path == top {
				return err
			}
			return nil // this group ended while we were looking
		}
		if !entry.IsDir() || isMachine(path) || isRepeatedLimit(path) {
			return nil
		}
		processes, _ := os.ReadFile(filepath.Join(path, "cgroup.procs"))
		limit, _ := readLimit(path)
		if len(processes) > 0 || limit > 0 {
			groups = append(groups, path)
		}
		return nil
	})
	return groups, err
}

// isRepeatedLimit is true for a pod whose containers have limits. Kubernetes
// adds those up and sets the sum on the pod too. We show the containers only,
// and readStat adds what the kernel counted on the pod.
func isRepeatedLimit(folder string) bool {
	if !isPod(folder) {
		return false
	}
	containers, _ := filepath.Glob(filepath.Join(folder, "*/"))
	for _, container := range containers {
		if limit, _ := readLimit(container); limit > 0 {
			return true
		}
	}
	return false
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// scan watches all groups at the same time, so 200 groups take as long as 1.
func scan(groups []string, wait time.Duration) []App {
	var apps []App
	var lock sync.Mutex
	var wg sync.WaitGroup
	for _, group := range groups {
		wg.Go(func() {
			limit, err := readLimit(group)
			if err != nil {
				return
			}
			rates, err := measure(group, wait)
			if err != nil {
				return // it ended or restarted while we were watching
			}
			cause, fix := explain(limit, rates)

			lock.Lock()
			defer lock.Unlock()
			apps = append(apps, App{group, limit, rates, cause, fix})
		})
	}
	wg.Wait()
	return apps
}

// showAll prints the throttled apps first, then the biggest CPU eaters.
func showAll() error {
	top, err := findTop()
	if err != nil {
		return err
	}
	groups, err := findGroups(top)
	if err != nil {
		return err
	}
	if len(groups) == 0 {
		return errors.New("found nothing to watch: older servers only list containers and services that have CPU settings")
	}
	fmt.Printf("watching %d groups on %d CPUs for 10 seconds...\n\n", len(groups), runtime.NumCPU())
	apps := scan(groups, 10*time.Second)

	sort.Slice(apps, func(i, j int) bool {
		a, b := apps[i].Rates, apps[j].Rates
		if a.Throttled != b.Throttled {
			return a.Throttled > b.Throttled
		}
		return a.Used > b.Used
	})

	pods := podNames("/var/log/containers")
	table := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "NAME\tLIMIT\tUSED\tTHROTTLED\tCAUSE\tFIX")
	for i, app := range apps {
		throttled := app.Cause != "not throttled"
		if !throttled && (i >= 15 || app.Rates.Used < 0.01) {
			continue
		}
		limit, fix := "none", "-"
		if app.Limit > 0 {
			limit = fmt.Sprintf("%.2f", app.Limit)
		}
		if throttled {
			fix = app.Fix
		}
		fmt.Fprintf(table, "%s\t%s\t%.2f\t%.0f%%\t%s\t%s\n",
			nameOf(app.Folder, top, pods), limit, app.Rates.Used, app.Rates.Throttled, app.Cause, fix)
	}
	if err := table.Flush(); err != nil {
		return err
	}
	if !isMachine(top) && os.Getenv("KUBERNETES_SERVICE_HOST") != "" {
		fmt.Println("\nThis is inside a pod. Kubernetes also limits the pod as a whole, which can't be seen from here.")
		fmt.Println("If it says 0% but the app is slow, run CPUeater on the node.")
	}
	return nil
}
