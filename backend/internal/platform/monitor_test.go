package platform

import (
	"io"
	"log/slog"
	"strings"
	"testing"
)

func TestLogHandlerMenyimpanGalatTerbaru(t *testing.T) {
	h := NewLogHandler(slog.NewTextHandler(io.Discard, nil))
	log := slog.New(h)
	log.Info("tidak disimpan")
	for i := range keepLogs + 5 {
		log.Error("gagal", "urutan", i)
	}
	log.With("modul", "uji").Warn(strings.Repeat("x", 1000))
	got := h.Recent()
	if len(got) != keepLogs {
		t.Fatalf("tersimpan %d, harus %d", len(got), keepLogs)
	}
	if got[0].Level != "WARN" || len([]rune(got[0].Text)) != maxLogText+1 {
		t.Errorf("terbaru dulu dan dipotong: %s %d", got[0].Level, len([]rune(got[0].Text)))
	}
	if got[1].Text != "gagal urutan=54" || got[len(got)-1].Text != "gagal urutan=6" {
		t.Errorf("urutan salah: %q ... %q", got[1].Text, got[len(got)-1].Text)
	}
}

func TestInfoUint(t *testing.T) {
	if n := infoUint("# Memory\r\nused_memory:12345\r\nused_memory_human:12K\r\n", "used_memory"); n != 12345 {
		t.Errorf("dapat %d", n)
	}
}
