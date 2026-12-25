//go:build !windows

package main

import "fmt"

// ErrDPAPIUnavailable is the typed unavailable error off Windows. Production
// protector construction fails loudly instead of faking DPAPI.
var ErrDPAPIUnavailable = fmt.Errorf("DPAPI unavailable on this platform")

type unavailableProtector struct{}

func NewDPAPIProtector() KeyProtector { return unavailableProtector{} }

func (unavailableProtector) Protect(plain []byte) ([]byte, error) { return nil, ErrDPAPIUnavailable }
func (unavailableProtector) Unprotect(blob []byte) []byte         { return nil }
