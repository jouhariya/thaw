package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Rates says what a group did while we watched it.
type Rates struct {
	Used      float64 // CPUs used on average, such as 0.2
	Throttled float64 // percent of periods in which it was frozen
}

// readStat returns the counters in cpu.stat by name.
// They only go up, from the moment the group is created.
func readStat(group string) (map[string]int64, error) {
	data, err := os.ReadFile(filepath.Join(group, "cpu.stat"))
	if err != nil {
		return nil, err
	}

	stat := make(map[string]int64)
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		value, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return nil, err
		}
		stat[fields[0]] = value
	}

	if _, ok := stat["usage_usec"]; !ok { // an older server
		stat["usage_usec"], err = readOldUsage(group)
		if err != nil {
			return nil, err
		}
	}

	// Kubernetes sets the same limit on a container and on the pod around it.
	// When both run out at once, the kernel may count that only on the pod.
	if pod := filepath.Dir(group); isRepeatedLimit(pod) {
		podStat, err := readStat(pod)
		if err != nil {
			return nil, err
		}
		stat["pod_periods"] = podStat["nr_periods"]
		stat["pod_throttled"] = podStat["nr_throttled"]
	}
	return stat, nil
}

// measure reads the counters, waits, and reads them again.
func measure(group string, wait time.Duration) (Rates, error) {
	before, err := readStat(group)
	if err != nil {
		return Rates{}, err
	}
	start := time.Now()
	time.Sleep(wait)
	after, err := readStat(group)
	if err != nil {
		return Rates{}, err
	}
	return computeRates(before, after, time.Since(start))
}

// computeRates turns two readings into averages.
func computeRates(before, after map[string]int64, passed time.Duration) (Rates, error) {
	change := func(name string) int64 { return after[name] - before[name] }
	if change("usage_usec") < 0 || change("nr_periods") < 0 || change("nr_throttled") < 0 {
		return Rates{}, errors.New("the app restarted while we were watching, run it again")
	}

	own := percent(change("nr_throttled"), change("nr_periods"))
	pod := percent(change("pod_throttled"), change("pod_periods"))
	return Rates{
		Used:      float64(change("usage_usec")) / float64(passed.Microseconds()),
		Throttled: max(own, pod), // a frozen pod freezes everything in it
	}, nil
}

func percent(part, whole int64) float64 {
	if whole <= 0 {
		return 0 // idle, or no limit
	}
	return 100 * float64(part) / float64(whole)
}
