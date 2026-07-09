// Package sysinfo, Linux /proc dosya sisteminden sistem metriklerini okur.
// Collector arka planda örnekler, kısa bir geçmiş tutar ve SSE aboneleri besler.
package sysinfo

import (
	"bufio"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Sample, panele giden tek bir metrik anlık görüntüsüdür.
type Sample struct {
	T         int64   `json:"t"` // unix millisaniye
	CPU       float64 `json:"cpu"`
	MemTotal  uint64  `json:"memTotal"`
	MemUsed   uint64  `json:"memUsed"`
	SwapTotal uint64  `json:"swapTotal"`
	SwapUsed  uint64  `json:"swapUsed"`
	NetRx     float64 `json:"netRx"` // bayt/sn
	NetTx     float64 `json:"netTx"`
	Load1     float64 `json:"load1"`
	Load5     float64 `json:"load5"`
	Load15    float64 `json:"load15"`
	Uptime    float64 `json:"uptime"`
	Disks     []Disk  `json:"disks"`
}

// Disk, bağlı bir dosya sisteminin doluluk bilgisidir.
type Disk struct {
	Mount string `json:"mount"`
	FS    string `json:"fs"`
	Total uint64 `json:"total"`
	Used  uint64 `json:"used"`
}

// Host, açılışta bir kez okunan sabit sistem bilgileridir.
type Host struct {
	Hostname string `json:"hostname"`
	OS       string `json:"os"`
	Kernel   string `json:"kernel"`
	Arch     string `json:"arch"`
	CPUModel string `json:"cpuModel"`
	Cores    int    `json:"cores"`
}

type cpuTimes struct {
	total, idle uint64
}

type netTotals struct {
	rx, tx uint64
	at     time.Time
}

// Collector, interval aralıklarla örnek alır ve son historySize örneği saklar.
type Collector struct {
	interval time.Duration

	mu      sync.Mutex
	history []Sample
	subs    map[chan Sample]struct{}

	prevCPU cpuTimes
	prevNet netTotals

	procMu    sync.Mutex
	prevProc  map[int]uint64 // pid -> utime+stime
	prevTotal uint64         // toplam jiffy
}

const historySize = 150 // 2 sn aralıkla ~5 dakika

func NewCollector(interval time.Duration) *Collector {
	c := &Collector{
		interval: interval,
		subs:     make(map[chan Sample]struct{}),
		prevProc: make(map[int]uint64),
	}
	c.prevCPU, _ = readCPUTimes()
	c.prevNet = readNetTotals()
	return c
}

// Run, örnekleme döngüsünü başlatır; kendi goroutine'inde çağrılmalıdır.
func (c *Collector) Run() {
	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()
	for range ticker.C {
		s := c.sample()
		c.mu.Lock()
		c.history = append(c.history, s)
		if len(c.history) > historySize {
			c.history = c.history[len(c.history)-historySize:]
		}
		for ch := range c.subs {
			select {
			case ch <- s:
			default: // yavaş abone örnek kaçırır, döngüyü bloklamaz
			}
		}
		c.mu.Unlock()
	}
}

// Subscribe, canlı örnek kanalı ve mevcut geçmişi döner.
func (c *Collector) Subscribe() (ch chan Sample, history []Sample) {
	ch = make(chan Sample, 8)
	c.mu.Lock()
	c.subs[ch] = struct{}{}
	history = append([]Sample(nil), c.history...)
	c.mu.Unlock()
	return ch, history
}

func (c *Collector) Unsubscribe(ch chan Sample) {
	c.mu.Lock()
	delete(c.subs, ch)
	c.mu.Unlock()
}

func (c *Collector) sample() Sample {
	now := time.Now()
	s := Sample{T: now.UnixMilli()}

	if cur, err := readCPUTimes(); err == nil {
		dTotal := cur.total - c.prevCPU.total
		dIdle := cur.idle - c.prevCPU.idle
		if dTotal > 0 {
			s.CPU = 100 * (1 - float64(dIdle)/float64(dTotal))
			if s.CPU < 0 {
				s.CPU = 0
			}
		}
		c.prevCPU = cur
	}

	mem := readMeminfo()
	s.MemTotal, s.MemUsed = mem.total, mem.used
	s.SwapTotal, s.SwapUsed = mem.swapTotal, mem.swapUsed

	cur := readNetTotals()
	if dt := cur.at.Sub(c.prevNet.at).Seconds(); dt > 0 && c.prevNet.at.Unix() > 0 {
		if cur.rx >= c.prevNet.rx {
			s.NetRx = float64(cur.rx-c.prevNet.rx) / dt
		}
		if cur.tx >= c.prevNet.tx {
			s.NetTx = float64(cur.tx-c.prevNet.tx) / dt
		}
	}
	c.prevNet = cur

	s.Load1, s.Load5, s.Load15 = readLoadavg()
	s.Uptime = readUptime()
	s.Disks = readDisks()
	return s
}

func readCPUTimes() (cpuTimes, error) {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return cpuTimes{}, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 8 || fields[0] != "cpu" {
			continue
		}
		var t cpuTimes
		for i := 1; i < len(fields) && i <= 8; i++ {
			v, _ := strconv.ParseUint(fields[i], 10, 64)
			t.total += v
			if i == 4 || i == 5 { // idle + iowait
				t.idle += v
			}
		}
		return t, nil
	}
	return cpuTimes{}, os.ErrNotExist
}

type meminfo struct {
	total, used, swapTotal, swapUsed uint64
}

func readMeminfo() meminfo {
	var m meminfo
	var available, swapFree uint64
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return m
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		v, _ := strconv.ParseUint(fields[1], 10, 64)
		v *= 1024 // meminfo kB verir
		switch fields[0] {
		case "MemTotal:":
			m.total = v
		case "MemAvailable:":
			available = v
		case "SwapTotal:":
			m.swapTotal = v
		case "SwapFree:":
			swapFree = v
		}
	}
	if m.total >= available {
		m.used = m.total - available
	}
	if m.swapTotal >= swapFree {
		m.swapUsed = m.swapTotal - swapFree
	}
	return m
}

func readNetTotals() netTotals {
	t := netTotals{at: time.Now()}
	f, err := os.Open("/proc/net/dev")
	if err != nil {
		return t
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		idx := strings.IndexByte(line, ':')
		if idx < 0 {
			continue
		}
		iface := strings.TrimSpace(line[:idx])
		if iface == "lo" {
			continue
		}
		fields := strings.Fields(line[idx+1:])
		if len(fields) < 9 {
			continue
		}
		rx, _ := strconv.ParseUint(fields[0], 10, 64)
		tx, _ := strconv.ParseUint(fields[8], 10, 64)
		t.rx += rx
		t.tx += tx
	}
	return t
}

func readLoadavg() (l1, l5, l15 float64) {
	raw, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return
	}
	fields := strings.Fields(string(raw))
	if len(fields) >= 3 {
		l1, _ = strconv.ParseFloat(fields[0], 64)
		l5, _ = strconv.ParseFloat(fields[1], 64)
		l15, _ = strconv.ParseFloat(fields[2], 64)
	}
	return
}

func readUptime() float64 {
	raw, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(raw))
	if len(fields) < 1 {
		return 0
	}
	up, _ := strconv.ParseFloat(fields[0], 64)
	return up
}

// readDisks, /proc/mounts içinden gerçek dosya sistemlerini seçer.
// Kök dizin, aygıtı /dev altında olmasa da (ör. overlay) her zaman dahildir.
func readDisks() []Disk {
	f, err := os.Open("/proc/mounts")
	if err != nil {
		return nil
	}
	defer f.Close()

	seen := make(map[string]bool)
	var disks []Disk
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 3 {
			continue
		}
		device, mount, fstype := fields[0], fields[1], fields[2]
		if mount != "/" && !strings.HasPrefix(device, "/dev/") {
			continue
		}
		if strings.HasPrefix(device, "/dev/loop") || seen[device+"\x00"+mount] {
			continue
		}
		var st syscall.Statfs_t
		if err := syscall.Statfs(mount, &st); err != nil || st.Blocks == 0 {
			continue
		}
		total := st.Blocks * uint64(st.Bsize)
		free := st.Bavail * uint64(st.Bsize)
		seen[device+"\x00"+mount] = true
		disks = append(disks, Disk{Mount: mount, FS: fstype, Total: total, Used: total - free})
		if len(disks) >= 8 {
			break
		}
	}
	return disks
}

// ReadHost, sabit sistem bilgilerini toplar.
func ReadHost() Host {
	h := Host{Arch: runtime.GOARCH, Cores: runtime.NumCPU()}
	h.Hostname, _ = os.Hostname()

	if raw, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		h.Kernel = strings.TrimSpace(string(raw))
	}
	if raw, err := os.ReadFile("/etc/os-release"); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			if v, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
				h.OS = strings.Trim(v, `"`)
				break
			}
		}
	}
	if f, err := os.Open("/proc/cpuinfo"); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			if name, ok := strings.CutPrefix(sc.Text(), "model name"); ok {
				h.CPUModel = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(name), ":"))
				break
			}
		}
		f.Close()
	}
	return h
}

// pagesize, RSS hesabında kullanılır.
var pagesize = uint64(os.Getpagesize())

func procPath(pid int, parts ...string) string {
	return filepath.Join(append([]string{"/proc", strconv.Itoa(pid)}, parts...)...)
}
