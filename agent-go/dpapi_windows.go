//go:build windows

package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// DpapiMachineProtector mirrors DpapiMachineProtector: CryptProtectData with
// CRYPTPROTECT_LOCAL_MACHINE(0x4)|CRYPTPROTECT_UI_FORBIDDEN(0x1); unprotect
// with UI_FORBIDDEN, any error -> nil. Machine scope lets the user-session
// tray agent write the key the LOCAL SERVICE sign-in reads.
type DpapiMachineProtector struct{}

func NewDPAPIProtector() KeyProtector { return DpapiMachineProtector{} }

func dataBlob(b []byte) windows.DataBlob {
	return windows.DataBlob{
		Size: uint32(len(b)),
		Data: (*byte)(unsafe.Pointer(&b[0])),
	}
}

func (DpapiMachineProtector) Protect(plain []byte) ([]byte, error) {
	if len(plain) == 0 {
		plain = []byte{0}
	}
	in := dataBlob(plain)
	var out windows.DataBlob
	err := windows.CryptProtectData(&in, nil, nil, 0, nil, 0x4|0x1, &out)
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	res := unsafe.Slice(out.Data, out.Size)
	return append([]byte(nil), res...), nil
}

func (DpapiMachineProtector) Unprotect(blob []byte) []byte {
	if len(blob) == 0 {
		return nil
	}
	in := dataBlob(blob)
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&in, nil, nil, 0, nil, 0x1, &out); err != nil {
		return nil
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...)
}
