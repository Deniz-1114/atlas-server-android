package mobile

import (
	"fmt"
	"strings"
	"testing"
)

func TestLogRingBufferBasics(t *testing.T) {
	buf := &logRingBuffer{}
	if got := buf.Snapshot(); got != "" {
		t.Fatalf("expected empty snapshot, got %q", got)
	}

	_, _ = buf.Write([]byte("first line\r\nsecond line\npartial"))
	got := buf.Snapshot()
	want := "first line\nsecond line\npartial"
	if got != want {
		t.Fatalf("snapshot mismatch:\ngot:  %q\nwant: %q", got, want)
	}

	buf.Clear()
	if got := buf.Snapshot(); got != "" {
		t.Fatalf("expected empty snapshot after clear, got %q", got)
	}
}

func TestLogRingBufferEvictionAndLineLimit(t *testing.T) {
	buf := &logRingBuffer{}
	for i := 0; i < maxLogLines+25; i++ {
		_, _ = fmt.Fprintf(buf, "line-%d\n", i)
	}

	lines := strings.Split(buf.Snapshot(), "\n")
	if len(lines) != maxLogLines {
		t.Fatalf("expected %d lines, got %d", maxLogLines, len(lines))
	}
	if lines[0] != "line-25" {
		t.Fatalf("expected oldest kept line to be line-25, got %q", lines[0])
	}
	if lines[len(lines)-1] != fmt.Sprintf("line-%d", maxLogLines+24) {
		t.Fatalf("unexpected newest line: %q", lines[len(lines)-1])
	}

	buf.Clear()
	huge := strings.Repeat("x", maxLogLineBytes+500) + "\n"
	_, _ = buf.Write([]byte(huge))
	if gotLen := len(buf.Snapshot()); gotLen != maxLogLineBytes {
		t.Fatalf("expected truncated length %d, got %d", maxLogLineBytes, gotLen)
	}
}

func TestStoppedStateDefaults(t *testing.T) {
	if IsRunning() {
		t.Fatalf("expected server not running initially")
	}
	if got := GetUptimeSeconds(); got != 0 {
		t.Fatalf("expected 0 uptime when stopped, got %d", got)
	}
	if got := GetBaseURL(); got != "" {
		t.Fatalf("expected empty base URL when stopped, got %q", got)
	}
	if got := GetLANURL(); got != "" {
		t.Fatalf("expected empty LAN URL when stopped, got %q", got)
	}
}

func TestTier3LogCapacitySecurityConfigAndUIPrefs(t *testing.T) {
	if maxLogLines < 2000 {
		t.Fatalf("expected maxLogLines >= 2000, got %d", maxLogLines)
	}
	if err := SetLANSecurityConfig("192.168.1.0/24, 100.64.0.0/10", true); err != nil {
		t.Fatalf("expected valid allowlist to succeed: %v", err)
	}
	if err := SetLANSecurityConfig("not-a-valid-ip", true); err == nil {
		t.Fatalf("expected invalid allowlist to return error")
	}
	_ = SetLANSecurityConfig("", true)
	SetUIPrefs("light", "ocean", "en")
	SetUIPrefs("dark", "coral", "tr")
}
