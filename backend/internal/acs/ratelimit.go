package acs

import (
	"sync"
	"time"
)

// authLimiterMaxEntries bounds the table a flood of addresses could grow.
const authLimiterMaxEntries = 10000

// AuthLimiter blocks an address after too many failed authentications.
type AuthLimiter struct {
	max    int
	window time.Duration
	ban    time.Duration
	mu     sync.Mutex
	byIP   map[string]*authFailures
	now    func() time.Time
}

type authFailures struct {
	since        time.Time
	count        int
	blockedUntil time.Time
}

// NewAuthLimiter blocks an address for ban once it fails max times within window.
func NewAuthLimiter(max int, window, ban time.Duration) *AuthLimiter {
	return &AuthLimiter{max: max, window: window, ban: ban, byIP: map[string]*authFailures{}, now: time.Now}
}

// Fail records one failed authentication from ip.
func (l *AuthLimiter) Fail(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if len(l.byIP) >= authLimiterMaxEntries {
		l.sweep(now)
	}
	f := l.byIP[ip]
	if f == nil || now.Sub(f.since) > l.window {
		f = &authFailures{since: now, blockedUntil: blockedUntil(f)}
		l.byIP[ip] = f
	}
	f.count++
	if f.count >= l.max {
		f.blockedUntil = now.Add(l.ban)
		f.count, f.since = 0, now
	}
}

func blockedUntil(f *authFailures) time.Time {
	if f == nil {
		return time.Time{}
	}
	return f.blockedUntil
}

// Blocked reports whether ip is currently blocked.
func (l *AuthLimiter) Blocked(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	f := l.byIP[ip]
	return f != nil && l.now().Before(f.blockedUntil)
}

func (l *AuthLimiter) sweep(now time.Time) {
	for ip, f := range l.byIP {
		if now.Sub(f.since) > l.window && now.After(f.blockedUntil) {
			delete(l.byIP, ip)
		}
	}
}
