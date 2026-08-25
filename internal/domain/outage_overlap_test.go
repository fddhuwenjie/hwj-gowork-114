package domain

import (
	"testing"
	"time"
)

// base 用于构造重叠/相接场景的基准时刻。
var base = time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC)

// TestOverlapsAbuttingNotConflict 相接（首尾相接、端点相等）的时间区间不应被判为重叠。
// 业务要求"时间端点相接应可连续"：一个窗口结束时刻等于另一个窗口开始时刻时，二者可连续承接，不算冲突。
func TestOverlapsAbuttingNotConflict(t *testing.T) {
	cases := []struct {
		name         string
		aStart, aEnd time.Time
		bStart, bEnd time.Time
	}{
		{
			name:   "首尾相接_B紧跟A",
			aStart: base, aEnd: base.Add(2 * time.Hour), // A=[10:00,12:00]
			bStart: base.Add(2 * time.Hour),             // B 起点 == A 终点
			bEnd:   base.Add(4 * time.Hour),             // B=[12:00,14:00]
		},
		{
			name:   "首尾相接_A紧跟B_反向",
			aStart: base.Add(2 * time.Hour), aEnd: base.Add(4 * time.Hour), // A=[12:00,14:00]
			bStart: base, bEnd: base.Add(2 * time.Hour),                    // B=[10:00,12:00] A 起点 == B 终点
		},
		{
			name:   "零点处相接_A终于午夜B起于午夜",
			aStart: time.Date(2026, 3, 3, 0, 0, 0, 0, time.UTC).Add(-2 * time.Hour), // 前夜 22:00
			aEnd:   time.Date(2026, 3, 3, 0, 0, 0, 0, time.UTC),                       // 午夜零点
			bStart: time.Date(2026, 3, 3, 0, 0, 0, 0, time.UTC),                       // 午夜零点
			bEnd:   time.Date(2026, 3, 3, 0, 0, 0, 0, time.UTC).Add(2 * time.Hour),  // 凌晨 02:00
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if Overlaps(c.aStart, c.aEnd, c.bStart, c.bEnd) {
				t.Fatalf("相接窗口被误判为重叠(冲突)，违反业务要求: A=[%s,%s] B=[%s,%s]",
					c.aStart, c.aEnd, c.bStart, c.bEnd)
			}
		})
	}
}

// TestOverlapsGenuineOverlap 真正的时间重叠仍应判为重叠。
func TestOverlapsGenuineOverlap(t *testing.T) {
	cases := []struct {
		name         string
		aStart, aEnd time.Time
		bStart, bEnd time.Time
	}{
		{
			name:   "部分重叠",
			aStart: base, aEnd: base.Add(4 * time.Hour), // A=[10:00,14:00]
			bStart: base.Add(3 * time.Hour),             // B=[13:00,15:00]
			bEnd:   base.Add(5 * time.Hour),
		},
		{
			name:   "B完全包含于A",
			aStart: base, aEnd: base.Add(4 * time.Hour), // A=[10:00,14:00]
			bStart: base.Add(1 * time.Hour),             // B=[11:00,12:00]
			bEnd:   base.Add(2 * time.Hour),
		},
		{
			name:   "A完全包含于B_反向",
			aStart: base.Add(1 * time.Hour), aEnd: base.Add(2 * time.Hour), // A=[11:00,12:00]
			bStart: base, bEnd: base.Add(4 * time.Hour),                    // B=[10:00,14:00]
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if !Overlaps(c.aStart, c.aEnd, c.bStart, c.bEnd) {
				t.Fatalf("真正重叠的窗口未被判为重叠: A=[%s,%s] B=[%s,%s]",
					c.aStart, c.aEnd, c.bStart, c.bEnd)
			}
		})
	}
}
