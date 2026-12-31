//go:build linux

package webui

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func sampleMonitorResources() *monitorResources {
	out := &monitorResources{At: time.Now().UTC()}
	var usage syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &usage) == nil {
		ms := (usage.Utime.Nano() + usage.Stime.Nano()) / int64(time.Millisecond)
		out.ProcessCPUTimeMS = &ms
	}
	readResourceKiB("/proc/self/status", map[string]**uint64{"VmRSS:": &out.ProcessRSSKiB, "VmHWM:": &out.ProcessPeakRSSKiB})
	readResourceKiB("/proc/meminfo", map[string]**uint64{"MemTotal:": &out.SystemMemTotalKiB, "MemAvailable:": &out.SystemMemAvailKiB})
	f, err := os.Open("/proc/stat")
	if err == nil {
		defer f.Close()
		sc := bufio.NewScanner(f)
		if sc.Scan() {
			parts := strings.Fields(sc.Text())
			if len(parts) >= 9 && parts[0] == "cpu" {
				var total, idle uint64
				valid := true
				for i, part := range parts[1:9] {
					n, err := strconv.ParseUint(part, 10, 64)
					if err != nil {
						valid = false
						break
					}
					total += n
					if i == 3 || i == 4 {
						idle += n
					}
				}
				if valid {
					out.SystemCPUTotalTicks, out.SystemCPUIdleTicks = &total, &idle
				}
			}
		}
	}
	return out
}

func readResourceKiB(path string, fields map[string]**uint64) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		parts := strings.Fields(sc.Text())
		if len(parts) != 3 || parts[2] != "kB" || fields[parts[0]] == nil {
			continue
		}
		if n, err := strconv.ParseUint(parts[1], 10, 64); err == nil {
			*fields[parts[0]] = &n
		}
	}
}
