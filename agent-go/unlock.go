package main

import (
	"encoding/binary"
	"fmt"
	"time"
	"unicode/utf16"
)

// Named-pipe protocol to the credential provider (PipeFrames.kt, matching
// credential-provider PipeProtocol.h): request = u32 version(1) + u32 length
// + UTF-16LE password bytes (no NUL); reply = 8 bytes u32 status+u32 substatus.

const (
	pipeVersion              = 1
	statusProviderClosed     = 0xFFFFFFFF // STATUS_PROVIDER_CLOSED
	statusLogonFailure       = 0xC000006D // STATUS_LOGON_FAILURE
	statusWrongPasswordSub   = 0xC000006A // STATUS_WRONG_PASSWORD (substatus)
	pipeName                 = `\\.\pipe\wake-unlock`
	credsProviderRegistryKey = `SOFTWARE\Microsoft\Windows\CurrentVersion\Authentication\Credential Providers\{8C5D3B0E-6A41-4C7E-9F2B-5D1A7E3C9B04}`
)

func EncodePipeRequest(passwordUTF8 []byte) []byte {
	runes := []rune(string(passwordUTF8))
	u16 := utf16.Encode(runes)
	frame := make([]byte, 8+len(u16)*2)
	binary.LittleEndian.PutUint32(frame[0:4], pipeVersion)
	binary.LittleEndian.PutUint32(frame[4:8], uint32(len(u16)*2))
	for i, v := range u16 {
		binary.LittleEndian.PutUint16(frame[8+i*2:], v)
	}
	return frame
}

func DecodePipeReply(b []byte) (status, substatus uint32, ok bool) {
	if len(b) != 8 {
		return 0, 0, false
	}
	return binary.LittleEndian.Uint32(b[0:4]), binary.LittleEndian.Uint32(b[4:8]), true
}

func pipeReplyToResponse(status, substatus uint32) UnlockResponse {
	switch {
	case status == 0:
		return UnlockResponse{Result: UnlockUnlocked}
	case status == statusLogonFailure || substatus == statusWrongPasswordSub:
		nt := int64(status)
		return UnlockResponse{Result: UnlockWrongPassword, NTStatus: &nt}
	default:
		nt := int64(status)
		return UnlockResponse{Result: UnlockFailed, NTStatus: &nt}
	}
}

// PipeChannel is one connected pipe conversation.
type PipeChannel interface {
	OwnerSID() string
	Write(p []byte) error
	// Read returns reply bytes, or (nil, true) on timeout.
	Read(timeout time.Duration) (reply []byte, timedOut bool)
	Close()
}

// PipeHost abstracts WindowsPipeHost for tests.
type PipeHost interface {
	Installed() bool
	PipeExists() bool
	// Connect returns nil channel when the single pipe instance is busy.
	Connect() PipeChannel
	WakeDisplay()
}

// PipeUnlockRelay mirrors PipeUnlockRelay.kt. It zeroes the password on
// every path. sleep is injectable for tests.
type PipeUnlockRelay struct {
	host    PipeHost
	log     func(string)
	timeout time.Duration
	settle  time.Duration
	sleep   func(time.Duration)
}

func NewPipeUnlockRelay(host PipeHost, log func(string)) *PipeUnlockRelay {
	return &PipeUnlockRelay{
		host: host, log: log,
		timeout: 15000 * time.Millisecond,
		settle:  1000 * time.Millisecond,
		sleep:   time.Sleep,
	}
}

// LockScreen: true = locked, false = unlocked, nil = module not installed.
func (r *PipeUnlockRelay) LockScreen() *bool {
	if !r.host.Installed() {
		return nil
	}
	v := r.host.PipeExists()
	return &v
}

func (r *PipeUnlockRelay) Relay(password []byte) UnlockResponse {
	defer clearBytes(password)
	if !r.host.Installed() {
		return UnlockResponse{Result: UnlockNoModule}
	}
	ch := r.host.Connect()
	if ch == nil {
		if r.host.PipeExists() {
			return UnlockResponse{Result: UnlockFailed}
		}
		return UnlockResponse{Result: UnlockNotLocked}
	}
	defer ch.Close()

	if owner := ch.OwnerSID(); owner != "S-1-5-18" {
		if r.log != nil {
			r.log(fmt.Sprintf("unlock: refused pipe owned by %s", ownerDisplay(owner)))
		}
		return UnlockResponse{Result: UnlockFailed}
	}

	r.host.WakeDisplay()
	frame := EncodePipeRequest(password)
	err := ch.Write(frame)
	clearBytes(frame)
	if err != nil {
		if r.log != nil {
			r.log(fmt.Sprintf("unlock: relay failed: %v", err))
		}
		return UnlockResponse{Result: UnlockFailed}
	}

	reply, timedOut := ch.Read(r.timeout)
	if timedOut {
		return UnlockResponse{Result: UnlockTimeout}
	}
	if len(reply) == 0 {
		return r.settledResult()
	}
	status, substatus, ok := DecodePipeReply(reply)
	if !ok {
		return UnlockResponse{Result: UnlockFailed}
	}
	if status == statusProviderClosed {
		return r.settledResult()
	}
	return pipeReplyToResponse(status, substatus)
}

func (r *PipeUnlockRelay) settledResult() UnlockResponse {
	r.sleep(r.settle)
	if r.host.PipeExists() {
		return UnlockResponse{Result: UnlockFailed}
	}
	return UnlockResponse{Result: UnlockUnlocked}
}

func ownerDisplay(sid string) string {
	if sid == "" {
		return "null"
	}
	return sid
}

func clearBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
