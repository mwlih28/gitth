package sysinfo

import (
	"os"
	"os/user"
	goruntime "runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

// Process, süreç listesindeki tek satırdır.
type Process struct {
	PID     int     `json:"pid"`
	User    string  `json:"user"`
	Name    string  `json:"name"`
	Cmdline string  `json:"cmdline"`
	State   string  `json:"state"`
	CPU     float64 `json:"cpu"` // yüzde, tek çekirdek = 100 tabanlı değil; toplam kapasiteye göre
	RSS     uint64  `json:"rss"` // bayt
}

var (
	uidCacheMu sync.Mutex
	uidCache   = map[string]string{}
)

func lookupUser(uid string) string {
	uidCacheMu.Lock()
	defer uidCacheMu.Unlock()
	if name, ok := uidCache[uid]; ok {
		return name
	}
	name := uid
	if u, err := user.LookupId(uid); err == nil {
		name = u.Username
	}
	uidCache[uid] = name
	return name
}

// ListProcesses, /proc'u tarar. CPU yüzdesi bir önceki çağrıdan bu yana geçen
// jiffy farkına göre hesaplanır; ilk çağrıda 0 görünür.
func (c *Collector) ListProcesses() []Process {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	total, _ := readCPUTimes()

	c.procMu.Lock()
	defer c.procMu.Unlock()
	dTotal := total.total - c.prevTotal
	newPrev := make(map[int]uint64, len(c.prevProc))

	var procs []Process
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || !e.IsDir() {
			continue
		}
		p, ticks, ok := readProc(pid)
		if !ok {
			continue
		}
		newPrev[pid] = ticks
		if prev, seen := c.prevProc[pid]; seen && dTotal > 0 && ticks >= prev {
			// /proc/stat toplamı tüm çekirdeklerin toplamıdır; çekirdek sayısıyla
			// çarpınca tek çekirdek = %100 tabanına (top ile aynı) gelir.
			p.CPU = 100 * float64(ticks-prev) / float64(dTotal) * float64(goruntime.NumCPU())
		}
		procs = append(procs, p)
	}
	c.prevProc = newPrev
	c.prevTotal = total.total

	sort.Slice(procs, func(i, j int) bool {
		if procs[i].CPU != procs[j].CPU {
			return procs[i].CPU > procs[j].CPU
		}
		return procs[i].RSS > procs[j].RSS
	})
	if len(procs) > 400 {
		procs = procs[:400]
	}
	return procs
}

func readProc(pid int) (Process, uint64, bool) {
	raw, err := os.ReadFile(procPath(pid, "stat"))
	if err != nil {
		return Process{}, 0, false
	}
	stat := string(raw)
	// comm alanı parantez içindedir ve boşluk içerebilir; son ')' aranır.
	open := strings.IndexByte(stat, '(')
	close := strings.LastIndexByte(stat, ')')
	if open < 0 || close < open {
		return Process{}, 0, false
	}
	p := Process{PID: pid, Name: stat[open+1 : close]}
	fields := strings.Fields(stat[close+1:])
	if len(fields) < 22 {
		return Process{}, 0, false
	}
	p.State = fields[0]
	utime, _ := strconv.ParseUint(fields[11], 10, 64)
	stime, _ := strconv.ParseUint(fields[12], 10, 64)
	rssPages, _ := strconv.ParseUint(fields[21], 10, 64)
	p.RSS = rssPages * pagesize

	if raw, err := os.ReadFile(procPath(pid, "cmdline")); err == nil && len(raw) > 0 {
		p.Cmdline = strings.TrimSpace(strings.ReplaceAll(string(raw), "\x00", " "))
	}
	if p.Cmdline == "" {
		p.Cmdline = "[" + p.Name + "]"
	}
	if raw, err := os.ReadFile(procPath(pid, "status")); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			if v, ok := strings.CutPrefix(line, "Uid:"); ok {
				f := strings.Fields(v)
				if len(f) > 0 {
					p.User = lookupUser(f[0])
				}
				break
			}
		}
	}
	return p, utime + stime, true
}

// KillProcess, sürece sinyal gönderir. signal boşsa SIGTERM kullanılır.
func KillProcess(pid int, signal string) error {
	sig := syscall.SIGTERM
	if signal == "KILL" {
		sig = syscall.SIGKILL
	}
	return syscall.Kill(pid, sig)
}
