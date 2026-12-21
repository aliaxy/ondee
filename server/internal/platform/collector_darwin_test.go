//go:build darwin

package platform

import (
	"log/slog"
	"testing"
	"time"
)

func TestDarwinCollectorLiveSample(t *testing.T) {
	c, err := newDarwinCollector(slog.Default())
	if err != nil {
		t.Fatalf("newDarwinCollector: %v", err)
	}

	s1, err := c.Collect(t.Context())
	if err != nil {
		t.Fatalf("Collect(1): %v", err)
	}
	if s1.RAMTotalGB <= 0 || s1.RAMUsedGB <= 0 || s1.RAMPercent <= 0 || s1.RAMPercent > 100 {
		t.Fatalf("unexpected RAM sample: %+v", s1)
	}

	time.Sleep(100 * time.Millisecond)
	s2, err := c.Collect(t.Context())
	if err != nil {
		t.Fatalf("Collect(2): %v", err)
	}
	if s2.CPUPercent < 0 || s2.CPUPercent > 100 {
		t.Fatalf("CPU percent out of range: %v", s2.CPUPercent)
	}
	if s2.NetRxBytesPS < 0 || s2.NetTxBytesPS < 0 {
		t.Fatalf("negative network speed: rx=%v tx=%v", s2.NetRxBytesPS, s2.NetTxBytesPS)
	}
	if s2.GPUPercent != nil && (*s2.GPUPercent < 0 || *s2.GPUPercent > 100) {
		t.Fatalf("GPU percent out of range: %v", *s2.GPUPercent)
	}
	if s2.DiskTotalGB == nil || *s2.DiskTotalGB <= 0 || s2.DiskPercent == nil || *s2.DiskPercent < 0 || *s2.DiskPercent > 100 {
		t.Fatalf("unexpected disk space sample: total=%v pct=%v", s2.DiskTotalGB, s2.DiskPercent)
	}
	if len(s2.DiskVolumes) == 0 || s2.UptimeSec == nil || *s2.UptimeSec == 0 {
		t.Fatalf("expected non-empty disk volumes and uptime, vols=%d uptime=%v", len(s2.DiskVolumes), s2.UptimeSec)
	}
	if s2.DiskReadBytesPS != nil && *s2.DiskReadBytesPS < 0 {
		t.Fatalf("negative disk read rate: %v", *s2.DiskReadBytesPS)
	}
	if s2.BatteryPct != nil && (*s2.BatteryPct < 0 || *s2.BatteryPct > 100) {
		t.Fatalf("battery percent out of range: %v", *s2.BatteryPct)
	}
	diags := c.Diagnostics()
	if len(diags) < 5 {
		t.Fatalf("expected sensor diagnostics entries, got %+v", diags)
	}

	c.Reset()
	s3, err := c.Collect(t.Context())
	if err != nil {
		t.Fatalf("Collect after Reset: %v", err)
	}
	if s3.CPUPercent != 0 {
		t.Fatalf("expected baseline CPU=0 right after Reset, got %v", s3.CPUPercent)
	}
}
