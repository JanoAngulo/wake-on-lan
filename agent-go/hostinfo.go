package main

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// NicInfo is one IPv4 address on one adapter (LanInterface.kt NicInfo).
type NicInfo struct {
	Name        string
	DisplayName string
	IPv4        string
	PrefixLen   int
	MAC         *string // uppercase colon form, nil when unknown
	Up          bool
}

var wifiRe = regexp.MustCompile(`(?i)wi-?fi|wireless|wlan|802\.11`)

func LinkKind(adapterDisplayName string) string {
	if wifiRe.MatchString(adapterDisplayName) {
		return "Wi-Fi"
	}
	return "Ethernet"
}

func ipv4ToInt(ip string) uint32 {
	parts := strings.Split(ip, ".")
	if len(parts) != 4 {
		return 0
	}
	var v uint32
	for _, p := range parts {
		n, _ := strconv.Atoi(p)
		v = (v << 8) | uint32(n)
	}
	return v
}

func intToIPv4(v uint32) string {
	return fmt.Sprintf("%d.%d.%d.%d", (v>>24)&0xFF, (v>>16)&0xFF, (v>>8)&0xFF, v&0xFF)
}

func prefixMask(prefix int) uint32 {
	if prefix <= 0 {
		return 0
	}
	if prefix >= 32 {
		return 0xFFFFFFFF
	}
	return uint32(0xFFFFFFFF) << (32 - prefix)
}

func SameSubnet(a, b string, prefix int) bool {
	if prefix == 0 {
		return true
	}
	m := prefixMask(prefix)
	return ipv4ToInt(a)&m == ipv4ToInt(b)&m
}

func IsPrivate(ip string) bool {
	v := ipv4ToInt(ip)
	if (v>>24)&0xFF == 10 { // 10.0.0.0/8
		return true
	}
	if (v>>16)&0xFFFF == 0xC0A8 { // 192.168.0.0/16
		return true
	}
	// 172.16.0.0/12
	if (v>>24)&0xFF == 172 {
		second := (v >> 16) & 0xFF
		return second >= 16 && second <= 31
	}
	return false
}

func NetworkAddress(ip string, prefix int) string {
	return intToIPv4(ipv4ToInt(ip) & prefixMask(prefix))
}

var exclusionMarkers = []string{
	"radmin", "vpn", "vmware", "virtualbox", "tap-", "wsl", "loopback",
	"bluetooth", "tunnel", "wireguard", "tailscale", "wintun", "nordlynx",
}

func isExcluded(displayName string) bool {
	l := strings.ToLower(displayName)
	for _, m := range exclusionMarkers {
		if strings.Contains(l, m) {
			return true
		}
	}
	if strings.Contains(l, "virtual") && !strings.Contains(l, "hyper-v") && !strings.Contains(l, "vethernet") {
		return true
	}
	return false
}

func isVirtual(displayName string) bool {
	l := strings.ToLower(displayName)
	if isExcluded(displayName) {
		return true
	}
	return strings.Contains(l, "hyper-v") || strings.Contains(l, "vethernet")
}

// PickLanInterface mirrors LanInterface.pickLanInterface: gateway-subnet
// physical first, Hyper-V only on the gateway subnet, else first private
// non-virtual candidate.
func PickLanInterface(nics []NicInfo, gatewayIP *string) *NicInfo {
	var candidates []NicInfo
	for _, n := range nics {
		if n.Up && n.MAC != nil && !isExcluded(n.DisplayName) {
			candidates = append(candidates, n)
		}
	}
	if gatewayIP != nil {
		var onGateway []NicInfo
		for _, n := range candidates {
			if SameSubnet(n.IPv4, *gatewayIP, n.PrefixLen) {
				onGateway = append(onGateway, n)
			}
		}
		for i := range onGateway {
			if !isVirtual(onGateway[i].DisplayName) {
				return &onGateway[i]
			}
		}
		if len(onGateway) > 0 {
			return &onGateway[0]
		}
	}
	for i := range candidates {
		if !isVirtual(candidates[i].DisplayName) && IsPrivate(candidates[i].IPv4) {
			return &candidates[i]
		}
	}
	return nil
}

// ParseDefaultGateway mirrors WindowsSystem.parseDefaultGateway: between
// "Active Routes:" and "Persistent Routes:", rows with >=5 columns and
// col0==col1=="0.0.0.0"; winner is the lowest metric (col4), answer col2.
func ParseDefaultGateway(output string) *string {
	start := strings.Index(output, "Active Routes:")
	if start < 0 {
		return nil
	}
	rest := output[start:]
	if idx := strings.Index(rest, "Persistent Routes:"); idx >= 0 {
		rest = rest[:idx]
	}
	var best *string
	bestMetric := int64(-1)
	for _, line := range strings.Split(rest, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[0] != "0.0.0.0" || fields[1] != "0.0.0.0" {
			continue
		}
		metric, err := strconv.ParseInt(fields[4], 10, 64)
		if err != nil {
			continue
		}
		if bestMetric < 0 || metric < bestMetric {
			m := fields[2]
			best = &m
			bestMetric = metric
		}
	}
	return best
}

func Hostname() string {
	if v := os.Getenv("COMPUTERNAME"); v != "" {
		return v
	}
	h, _ := os.Hostname()
	return h
}

// HostInfo is the per-call snapshot served in status/discovery replies.
type HostInfo struct {
	Hostname string
	IP       string
	MAC      string
	Link     string
}

func FormatMAC(b []byte) string {
	parts := make([]string, len(b))
	for i, v := range b {
		parts[i] = fmt.Sprintf("%02X", v)
	}
	return strings.Join(parts, ":")
}
