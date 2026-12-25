//go:build windows

package main

import (
	"fmt"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// WindowsPipeHost mirrors WindowsPipeHost.kt (JNA) using golang.org/x/sys/windows
// plus LazyDLL for WaitNamedPipe/PeekNamedPipe, which x/sys does not wrap.

var (
	kernel32Pipe        = syscall.NewLazyDLL("kernel32.dll")
	procWaitNamedPipe   = kernel32Pipe.NewProc("WaitNamedPipeW")
	procPeekNamedPipe   = kernel32Pipe.NewProc("PeekNamedPipe")
	procReadFilePipe    = kernel32Pipe.NewProc("ReadFile")
	procWriteFilePipe   = kernel32Pipe.NewProc("WriteFile")
	procSetExecState    = kernel32Pipe.NewProc("SetThreadExecutionState")
	advapi32Pipe        = syscall.NewLazyDLL("advapi32.dll")
	procGetSecurityInfo = advapi32Pipe.NewProc("GetSecurityInfo")
)

const (
	errorSemTimeout = 121
	genericRead     = 0x80000000
	genericWrite    = 0x40000000
	readControl     = 0x00020000
	fileAttrNormal  = 0x80
	openExisting    = 3
)

type WindowsPipeHost struct{}

func NewWindowsPipeHost() *WindowsPipeHost { return &WindowsPipeHost{} }

func (WindowsPipeHost) Installed() bool { return RegistryKeyExists(credsProviderRegistryKey) }

func (WindowsPipeHost) PipeExists() bool {
	namePtr, err := windows.UTF16PtrFromString(pipeName)
	if err != nil {
		return false
	}
	r1, _, e1 := procWaitNamedPipe.Call(uintptr(unsafe.Pointer(namePtr)), uintptr(1))
	if r1 != 0 {
		return true
	}
	if errno, ok := e1.(syscall.Errno); ok {
		return uint32(errno) == errorSemTimeout
	}
	return false
}

func (WindowsPipeHost) WakeDisplay() {
	const esDisplayRequired = 0x2
	_, _, _ = procSetExecState.Call(uintptr(esDisplayRequired))
}

type windowsPipeChannel struct {
	handle windows.Handle
}

func (WindowsPipeHost) Connect() PipeChannel {
	namePtr, err := windows.UTF16PtrFromString(pipeName)
	if err != nil {
		return nil
	}
	h, err := windows.CreateFile(namePtr, genericRead|genericWrite|readControl, 0, nil, openExisting, fileAttrNormal, windows.Handle(0))
	if err != nil || h == windows.InvalidHandle {
		return nil
	}
	mode := uint32(windows.PIPE_READMODE_MESSAGE)
	if err := windows.SetNamedPipeHandleState(h, &mode, nil, nil); err != nil {
		_ = windows.CloseHandle(h)
		return nil
	}
	return &windowsPipeChannel{handle: h}
}

func (c *windowsPipeChannel) OwnerSID() string {
	var owner *windows.SID
	var sd *windows.SECURITY_DESCRIPTOR
	r1, _, _ := procGetSecurityInfo.Call(
		uintptr(c.handle),
		uintptr(2), // SE_KERNEL_OBJECT
		uintptr(1), // OWNER_SECURITY_INFORMATION
		uintptr(unsafe.Pointer(&owner)),
		0, 0, 0,
		uintptr(unsafe.Pointer(&sd)),
	)
	if r1 != 0 || owner == nil {
		return ""
	}
	if sd != nil {
		defer windows.LocalFree(windows.Handle(unsafe.Pointer(sd)))
	}
	s, err := sidToString(owner)
	if err != nil {
		return ""
	}
	return s
}

func (c *windowsPipeChannel) Write(p []byte) error {
	if len(p) == 0 {
		return nil
	}
	var written uint32
	r1, _, e1 := procWriteFilePipe.Call(
		uintptr(c.handle),
		uintptr(unsafe.Pointer(&p[0])),
		uintptr(len(p)),
		uintptr(unsafe.Pointer(&written)),
		0,
	)
	if r1 == 0 {
		return fmt.Errorf("pipe write failed: %v", e1)
	}
	return nil
}

func (c *windowsPipeChannel) Read(timeout time.Duration) ([]byte, bool) {
	deadline := time.Now().Add(timeout)
	for {
		var totalAvail uint32
		r1, _, _ := procPeekNamedPipe.Call(
			uintptr(c.handle), 0, 0,
			0, uintptr(unsafe.Pointer(&totalAvail)), 0,
		)
		if r1 == 0 {
			return []byte{}, false // broken pipe -> empty reply path
		}
		if totalAvail > 0 {
			buf := make([]byte, totalAvail)
			var read uint32
			rok, _, _ := procReadFilePipe.Call(
				uintptr(c.handle),
				uintptr(unsafe.Pointer(&buf[0])),
				uintptr(totalAvail),
				uintptr(unsafe.Pointer(&read)),
				0,
			)
			if rok == 0 {
				return []byte{}, false
			}
			return buf[:read], false
		}
		if time.Now().After(deadline) {
			return nil, true
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (c *windowsPipeChannel) Close() {
	_ = windows.CloseHandle(c.handle)
	c.handle = windows.InvalidHandle
}
