package platform

import (
	"context"
	"log/slog"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"
)

// ---------- galat terbaru ----------

const (
	keepLogs   = 50
	maxLogText = 300
)

type LogEntry struct {
	At    time.Time `json:"at"`
	Level string    `json:"level"`
	Text  string    `json:"text"`
}

type logRing struct {
	mu      sync.Mutex
	entries []LogEntry
}

// LogHandler meneruskan semua log ke handler asli dan menyimpan peringatan/galat terakhir di memori (hilang saat server dimulai ulang).
type LogHandler struct {
	slog.Handler
	ring *logRing
}

func NewLogHandler(next slog.Handler) *LogHandler { return &LogHandler{next, &logRing{}} }

func (h *LogHandler) Handle(ctx context.Context, r slog.Record) error {
	if r.Level >= slog.LevelWarn {
		var b strings.Builder
		b.WriteString(r.Message)
		r.Attrs(func(a slog.Attr) bool {
			b.WriteString(" " + a.Key + "=" + a.Value.String())
			return true
		})
		text := []rune(b.String())
		if len(text) > maxLogText {
			text = append(text[:maxLogText], '…')
		}
		h.ring.mu.Lock()
		h.ring.entries = append(h.ring.entries, LogEntry{r.Time, r.Level.String(), string(text)})
		if n := len(h.ring.entries); n > keepLogs {
			h.ring.entries = h.ring.entries[n-keepLogs:]
		}
		h.ring.mu.Unlock()
	}
	return h.Handler.Handle(ctx, r)
}

func (h *LogHandler) WithAttrs(a []slog.Attr) slog.Handler {
	return &LogHandler{h.Handler.WithAttrs(a), h.ring}
}

func (h *LogHandler) WithGroup(n string) slog.Handler {
	return &LogHandler{h.Handler.WithGroup(n), h.ring}
}

// Recent: catatan tersimpan, yang terbaru dulu.
func (h *LogHandler) Recent() []LogEntry {
	h.ring.mu.Lock()
	defer h.ring.mu.Unlock()
	out := append([]LogEntry{}, h.ring.entries...)
	slices.Reverse(out)
	return out
}

// ---------- keadaan server ----------

type Usage struct {
	Used  uint64  `json:"used"`
	Total uint64  `json:"total"`
	Pct   float64 `json:"pct"`
}

// Snapshot: angka yang gagal dibaca bernilai null (ditampilkan "tidak tersedia"), bukan nol.
type Snapshot struct {
	UptimeSeconds int64    `json:"uptime_seconds"`
	CPUPct        *float64 `json:"cpu_pct"`
	CPUCores      int      `json:"cpu_cores"`
	Memory        *Usage   `json:"memory"`
	Disk          *Usage   `json:"disk"` // drive tempat proses server berjalan
	Goroutines    int      `json:"goroutines"`
	HeapBytes     uint64   `json:"heap_bytes"`
	DB            struct {
		OK          bool    `json:"ok"`
		PingMS      float64 `json:"ping_ms"`
		SizeBytes   int64   `json:"size_bytes"`
		Connections int     `json:"connections"` // semua koneksi ke database ini
		PoolUsed    int32   `json:"pool_used"`
		PoolMax     int32   `json:"pool_max"`
	} `json:"db"`
	Redis struct {
		OK        bool    `json:"ok"`
		PingMS    float64 `json:"ping_ms"`
		UsedBytes uint64  `json:"used_bytes"`
		Keys      int64   `json:"keys"`
	} `json:"redis"`
}

var started = time.Now()

func since(t time.Time) float64 { return float64(time.Since(t).Microseconds()) / 1000 }

// Snapshot membaca keadaan server; bagian yang gagal tidak menggagalkan bagian lain. Hanya membaca.
func (d *Deps) Snapshot(ctx context.Context) Snapshot {
	s := Snapshot{UptimeSeconds: int64(time.Since(started).Seconds()), CPUCores: runtime.NumCPU(), Goroutines: runtime.NumGoroutine()}
	if p, err := cpu.PercentWithContext(ctx, 200*time.Millisecond, false); err == nil && len(p) == 1 {
		s.CPUPct = &p[0]
	}
	if m, err := mem.VirtualMemoryWithContext(ctx); err == nil {
		s.Memory = &Usage{m.Used, m.Total, m.UsedPercent}
	}
	if u, err := disk.UsageWithContext(ctx, "."); err == nil {
		s.Disk = &Usage{u.Used, u.Total, u.UsedPercent}
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	s.HeapBytes = ms.HeapAlloc

	t := time.Now()
	if err := d.DB.Ping(ctx); err == nil {
		s.DB.OK, s.DB.PingMS = true, since(t)
		d.DB.QueryRow(ctx, `SELECT pg_database_size(current_database()), (SELECT count(*) FROM pg_stat_activity WHERE datname=current_database())`).
			Scan(&s.DB.SizeBytes, &s.DB.Connections)
	}
	st := d.DB.Stat()
	s.DB.PoolUsed, s.DB.PoolMax = st.AcquiredConns(), st.MaxConns()

	t = time.Now()
	if err := d.Redis.Ping(ctx).Err(); err == nil {
		s.Redis.OK, s.Redis.PingMS = true, since(t)
		if info, err := d.Redis.Info(ctx, "memory").Result(); err == nil {
			s.Redis.UsedBytes = infoUint(info, "used_memory")
		}
		s.Redis.Keys, _ = d.Redis.DBSize(ctx).Result()
	}
	return s
}

// infoUint mengambil satu angka dari keluaran INFO Redis ("kunci:nilai" per baris).
func infoUint(info, key string) uint64 {
	for _, line := range strings.Split(info, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), key+":"); ok {
			n, _ := strconv.ParseUint(v, 10, 64)
			return n
		}
	}
	return 0
}
