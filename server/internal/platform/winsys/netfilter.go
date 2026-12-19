package winsys

import "strings"

const (
	// MIBIfRow2Size is the exact byte size of Windows' MIB_IF_ROW2 structure.
	MIBIfRow2Size = 1352

	// IfOperStatusUp matches Windows' IfOperStatusUp (1).
	IfOperStatusUp = 1
	// IfTypeSoftwareLoopback matches Windows' IF_TYPE_SOFTWARE_LOOPBACK (24).
	IfTypeSoftwareLoopback = 24
	// IfTypeTunnel matches Windows' IF_TYPE_TUNNEL (131).
	IfTypeTunnel = 131

	// IfFlagHardwareInterface is bit 0 of MIB_IF_ROW2.InterfaceAndOperStatusFlags.
	IfFlagHardwareInterface = 0x01
	// IfFlagFilterInterface is bit 1 of MIB_IF_ROW2.InterfaceAndOperStatusFlags.
	IfFlagFilterInterface = 0x02
)

// CPUTickDeltaPercent computes CPU busy percentage from two consecutive Win32
// GetSystemTimes samples (where kernel time includes idle time).
func CPUTickDeltaPercent(prevIdle, prevKernel, prevUser, idle, kernel, user uint64) float64 {
	var dIdle, dKernel, dUser uint64
	if idle > prevIdle {
		dIdle = idle - prevIdle
	}
	if kernel > prevKernel {
		dKernel = kernel - prevKernel
	}
	if user > prevUser {
		dUser = user - prevUser
	}
	dTotal := dKernel + dUser
	if dTotal == 0 || dIdle >= dTotal {
		return 0
	}
	return clampPercent(float64(dTotal-dIdle) * 100.0 / float64(dTotal))
}

// IsPhysicalWindowsAdapter reports whether a MIB_IF_ROW2 row represents an
// active physical network adapter whose RX/TX octets should be counted.
func IsPhysicalWindowsAdapter(ifType uint32, flags uint8, operStatus uint32, desc, alias string) bool {
	if operStatus != IfOperStatusUp {
		return false
	}
	if ifType == IfTypeSoftwareLoopback || ifType == IfTypeTunnel {
		return false
	}
	if flags&IfFlagHardwareInterface == 0 || flags&IfFlagFilterInterface != 0 {
		return false
	}

	combined := strings.ToLower(desc + " " + alias)
	for _, sub := range []string{
		"virtual",
		"vethernet",
		"hyper-v",
		"vmware",
		"virtualbox",
		"tailscale",
		"wireguard",
		"wintun",
		"tap-windows",
		"zerotier",
		"wsl",
		"loopback",
		"teredo",
		"isatap",
		"bluetooth",
		"npcap",
		"wan miniport",
		"pseudo-interface",
		"6to4",
		"km-test",
	} {
		if strings.Contains(combined, sub) {
			return false
		}
	}
	return true
}
