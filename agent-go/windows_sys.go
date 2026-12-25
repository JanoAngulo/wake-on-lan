//go:build windows

package main

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// SystemNics enumerates adapters via GetAdaptersAddresses (the only API
// carrying friendly names + MAC + prefix, which the LAN exclusion logic
// depends on). One NicInfo per IPv4 address.
func SystemNics() []NicInfo {
	var buf []byte
	size := uint32(15000)
	for {
		buf = make([]byte, size)
		err := windows.GetAdaptersAddresses(syscall.AF_INET, windows.GAA_FLAG_INCLUDE_PREFIX, 0, (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])), &size)
		if err == nil {
			break
		}
		if err != windows.ERROR_BUFFER_OVERFLOW {
			return fallbackNics()
		}
		if size == 0 {
			return fallbackNics()
		}
	}
	var out []NicInfo
	for a := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])); a != nil; a = a.Next {
		name := ""
		if a.FriendlyName != nil {
			name = windows.UTF16PtrToString(a.FriendlyName)
		}
		if a.AdapterName != nil {
			an := cStr(a.AdapterName)
			if name == "" {
				name = an
			}
		}
		_ = name
		display := name
		var macPtr *string
		if a.PhysicalAddressLength > 0 {
			mac := FormatMAC(a.PhysicalAddress[:a.PhysicalAddressLength])
			macPtr = &mac
		}
		up := a.OperStatus == windows.IfOperStatusUp
		// Loopback interfaces report OperStatus Up in Java too; Kotlin's
		// isUp && !isLoopback. Adapter type loopback is IF_TYPE_LOOPBACK(24).
		if a.IfType == 24 {
			up = false
		}
		for u := a.FirstUnicastAddress; u != nil; u = u.Next {
			ip := u.Address.IP()
			if ip == nil || ip.To4() == nil {
				continue
			}
			out = append(out, NicInfo{
				Name:        display,
				DisplayName: display,
				IPv4:        ip.To4().String(),
				PrefixLen:   int(u.OnLinkPrefixLength),
				MAC:         macPtr,
				Up:          up,
			})
		}
	}
	if len(out) == 0 {
		return fallbackNics()
	}
	return out
}

func cStr(p *byte) string {
	if p == nil {
		return ""
	}
	var sb strings.Builder
	for q := p; *q != 0; q = (*byte)(unsafe.Add(unsafe.Pointer(q), 1)) {
		sb.WriteByte(*q)
	}
	return sb.String()
}

func fallbackNics() []NicInfo { return stdlibNics() }

// SystemDefaultGateway runs `route print -4 0.0.0.0` and parses it (parity
// with WindowsSystem.defaultGateway: lowest metric, persistent excluded).
func SystemDefaultGateway() *string {
	cmd := exec.Command("route", "print", "-4", "0.0.0.0")
	out, err := cmd.CombinedOutput()
	if err != nil && len(out) == 0 {
		return nil
	}
	return ParseDefaultGateway(string(out))
}

func PickSystemLan() *NicInfo {
	return PickLanInterface(SystemNics(), SystemDefaultGateway())
}

// restrictToCurrentUser runs icacls like SecretStore.save (exit ignored).
func restrictToCurrentUser(file string) {
	user := os.Getenv("USERNAME")
	if user == "" {
		return
	}
	cmd := exec.Command("icacls", file, "/inheritance:r", "/grant:r", user+":F")
	_ = cmd.Run()
}

// IsInstallerFolder: real directory (not symlink) owned by SYSTEM or
// Administrators. Fail-closed on any error.
func IsInstallerFolder(dir string) bool {
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return false
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return false
	}
	sidStr, err := ownerSIDOfPath(dir)
	if err != nil {
		return false
	}
	return sidStr == "S-1-5-18" || sidStr == "S-1-5-32-544"
}

var (
	advapi32Sys         = syscall.NewLazyDLL("advapi32.dll")
	procGetNamedSecInfo = advapi32Sys.NewProc("GetNamedSecurityInfoW")
)

func ownerSIDOfPath(path string) (string, error) {
	namePtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	var owner *windows.SID
	var sd *windows.SECURITY_DESCRIPTOR
	r1, _, e1 := procGetNamedSecInfo.Call(
		uintptr(unsafe.Pointer(namePtr)),
		uintptr(1), // SE_FILE_OBJECT
		uintptr(1), // OWNER_SECURITY_INFORMATION
		uintptr(unsafe.Pointer(&owner)),
		0, 0, 0,
		uintptr(unsafe.Pointer(&sd)),
	)
	if r1 != 0 {
		return "", e1
	}
	if sd != nil {
		defer windows.LocalFree(windows.Handle(unsafe.Pointer(sd)))
	}
	if owner == nil {
		return "", nil
	}
	return sidToString(owner)
}

func sidToString(sid *windows.SID) (string, error) {
	var p *uint16
	if err := windows.ConvertSidToStringSid(sid, &p); err != nil {
		return "", err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(p)))
	return windows.UTF16PtrToString(p), nil
}

// RegistryKeyExists reports whether the HKLM key exists (pipe installed()).
func RegistryKeyExists(path string) bool {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	_ = k.Close()
	return true
}

var _ = strings.Contains
