package main

import "net"

// stdlibNics is the portable fallback (no friendly names; display name =
// interface name). Windows production enumerates via GetAdaptersAddresses.
func stdlibNics() []NicInfo {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []NicInfo
	for _, ifc := range ifaces {
		var macPtr *string
		if len(ifc.HardwareAddr) > 0 {
			m := FormatMAC([]byte(ifc.HardwareAddr))
			macPtr = &m
		}
		up := ifc.Flags&net.FlagUp != 0 && ifc.Flags&net.FlagLoopback == 0
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipnet.IP.To4()
			if ip4 == nil {
				continue
			}
			ones, _ := ipnet.Mask.Size()
			out = append(out, NicInfo{
				Name: ifc.Name, DisplayName: ifc.Name,
				IPv4: ip4.String(), PrefixLen: ones, MAC: macPtr, Up: up,
			})
		}
	}
	return out
}
