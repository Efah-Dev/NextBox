package config

import (
	"encoding/binary"
	"net"
	"syscall"
	"unsafe"
)

var procGetIpForwardTable = syscall.NewLazyDLL("iphlpapi.dll").NewProc("GetIpForwardTable")

// physicalDefault is the adapter of the IPv4 default route with the lowest
// metric, leaving out NextBox's own TUN adapter: where the test core's
// connections go while the TUN takes the system's default route. "" when
// it cannot tell.
func physicalDefault() string {
	tun, _ := net.InterfaceByName("NextBox")
	var size uint32
	procGetIpForwardTable.Call(0, uintptr(unsafe.Pointer(&size)), 0)
	if size == 0 {
		return ""
	}
	buf := make([]byte, size)
	if r, _, _ := procGetIpForwardTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 1); r != 0 {
		return ""
	}
	n := binary.LittleEndian.Uint32(buf)
	const row = 56 // MIB_IPFORWARDROW: 14 DWORDs
	best, bestMetric := 0, uint32(0)
	for i := uint32(0); i < n && 4+int(i+1)*row <= len(buf); i++ {
		r := buf[4+int(i)*row:]
		dest, mask := binary.LittleEndian.Uint32(r[0:]), binary.LittleEndian.Uint32(r[4:])
		index := int(binary.LittleEndian.Uint32(r[16:]))
		metric := binary.LittleEndian.Uint32(r[36:])
		if dest != 0 || mask != 0 || (tun != nil && index == tun.Index) {
			continue
		}
		if best == 0 || metric < bestMetric {
			best, bestMetric = index, metric
		}
	}
	if best == 0 {
		return ""
	}
	ifc, err := net.InterfaceByIndex(best)
	if err != nil {
		return ""
	}
	return ifc.Name
}
