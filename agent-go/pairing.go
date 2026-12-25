package main

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"sync"
	"time"
)

// PairingMode mirrors PairingMode.kt: 6-digit zero-padded code, TTL 120000ms,
// lazy expiry (alive at +119999ms, gone at +120000ms).
type PairingMode struct {
	clock func() int64
	ttlMs int64

	mu        sync.Mutex
	code      string
	expiresAt int64
}

func NewPairingMode(clock func() int64) *PairingMode {
	if clock == nil {
		clock = func() int64 { return time.Now().UnixMilli() }
	}
	return &PairingMode{clock: clock, ttlMs: 120000}
}

func (p *PairingMode) Begin() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	var v int64
	if err == nil {
		v = n.Int64()
	}
	code := fmt.Sprintf("%06d", v)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.code = code
	p.expiresAt = p.clock() + p.ttlMs
	return code
}

func (p *PairingMode) ActiveCode() *string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.code == "" {
		return nil
	}
	if p.clock() >= p.expiresAt {
		p.code = ""
		return nil
	}
	c := p.code
	return &c
}

func (p *PairingMode) IsPairing() bool { return p.ActiveCode() != nil }

func (p *PairingMode) End() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.code = ""
}
