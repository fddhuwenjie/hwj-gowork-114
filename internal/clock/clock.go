// Package clock 提供可注入的时钟抽象，便于测试与重启恢复场景的时间控制。
package clock

import (
	"sync"
	"time"
)

// Clock 为时钟接口，业务代码一律通过它获取当前时间。
type Clock interface {
	Now() time.Time
}

// Real 为真实时钟，返回 UTC 当前时间。
type Real struct{}

// Now 实现 Clock。
func (Real) Now() time.Time { return time.Now().UTC() }

// Fake 为可手动推进的测试时钟，线程安全。
type Fake struct {
	mu  sync.Mutex
	now time.Time
}

// NewFake 以给定时间构造测试时钟。
func NewFake(start time.Time) *Fake {
	return &Fake{now: start.UTC()}
}

// Now 实现 Clock。
func (f *Fake) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

// Set 直接设置当前时间。
func (f *Fake) Set(t time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = t.UTC()
}

// Advance 将当前时间向前推进 d。
func (f *Fake) Advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = f.now.Add(d)
}
