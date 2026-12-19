package winsys

import (
	"math"
	"testing"
)

func TestCPUTickDeltaPercent(t *testing.T) {
	// kernel includes idle: +1000 kernel (750 idle, 250 busy kernel) + 250 user = 1250 total, 500 busy = 40%.
	got := CPUTickDeltaPercent(1000, 2000, 500, 1750, 3000, 750)
	if math.Abs(got-40.0) > 0.01 {
		t.Fatalf("expected 40%%, got %v", got)
	}

	if got := CPUTickDeltaPercent(100, 200, 50, 100, 200, 50); got != 0 {
		t.Fatalf("expected 0%% for zero delta, got %v", got)
	}
	// Underflow/reset safety.
	if got := CPUTickDeltaPercent(500, 1000, 500, 100, 200, 100); got != 0 {
		t.Fatalf("expected 0%% on counter wrap, got %v", got)
	}
}

func TestIsPhysicalWindowsAdapter(t *testing.T) {
	cases := []struct {
		name       string
		ifType     uint32
		flags      uint8
		operStatus uint32
		desc       string
		alias      string
		want       bool
	}{
		{"Intel Ethernet", 6, IfFlagHardwareInterface, IfOperStatusUp, "Intel(R) Ethernet Controller I225-V", "Ethernet", true},
		{"Wi-Fi 6E", 71, IfFlagHardwareInterface, IfOperStatusUp, "Intel(R) Wi-Fi 6E AX211 160MHz", "Wi-Fi", true},
		{"Down NIC", 6, IfFlagHardwareInterface, 2, "Realtek PCIe GbE", "Ethernet 2", false},
		{"Loopback", IfTypeSoftwareLoopback, IfFlagHardwareInterface, IfOperStatusUp, "Software Loopback Interface 1", "Loopback", false},
		{"Tunnel", IfTypeTunnel, IfFlagHardwareInterface, IfOperStatusUp, "Microsoft Teredo Tunneling", "Teredo", false},
		{"WFP Filter", 6, IfFlagHardwareInterface | IfFlagFilterInterface, IfOperStatusUp, "Intel(R) Ethernet-WFP Native MAC Layer LightWeight Filter-0000", "Ethernet", false},
		{"Non-hardware", 6, 0, IfOperStatusUp, "Software Adapter", "Soft", false},
		{"Hyper-V vEthernet", 6, IfFlagHardwareInterface, IfOperStatusUp, "Hyper-V Virtual Ethernet Adapter", "vEthernet (WSL)", false},
		{"Tailscale Wintun", 53, IfFlagHardwareInterface, IfOperStatusUp, "Tailscale Tunnel", "Tailscale", false},
		{"Bluetooth PAN", 6, IfFlagHardwareInterface, IfOperStatusUp, "Bluetooth Device (Personal Area Network)", "Bluetooth Network Connection", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsPhysicalWindowsAdapter(tc.ifType, tc.flags, tc.operStatus, tc.desc, tc.alias); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
