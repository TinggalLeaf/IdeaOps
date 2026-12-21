package main

import (
	"sync"
	"time"
)

// 登录限流：同一邮箱在 10 分钟内失败 5 次即锁定 10 分钟，缓解暴力破解。
const (
	loginWindow       = 10 * time.Minute
	loginMaxFailures  = 5
	loginLockDuration = 10 * time.Minute
)

type loginAttempt struct {
	failures    int
	windowStart time.Time
	lockedUntil time.Time
}

type loginGuard struct {
	mu       sync.Mutex
	attempts map[string]*loginAttempt
}

func newLoginGuard() *loginGuard {
	return &loginGuard{attempts: map[string]*loginAttempt{}}
}

func (g *loginGuard) locked(email string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	attempt := g.attempts[email]
	return attempt != nil && time.Now().Before(attempt.lockedUntil)
}

func (g *loginGuard) failure(email string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	attempt := g.attempts[email]
	if attempt == nil || now.Sub(attempt.windowStart) > loginWindow {
		attempt = &loginAttempt{windowStart: now}
		g.attempts[email] = attempt
	}
	attempt.failures++
	if attempt.failures >= loginMaxFailures {
		attempt.lockedUntil = now.Add(loginLockDuration)
		attempt.failures = 0
		attempt.windowStart = now
	}
}

func (g *loginGuard) success(email string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.attempts, email)
}

func (g *loginGuard) hasFailures(email string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	attempt := g.attempts[email]
	return attempt != nil && attempt.failures > 0 && time.Since(attempt.windowStart) <= loginWindow
}
