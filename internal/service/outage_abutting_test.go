package service

import (
	"testing"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/testutil"
)

// TestOutageConflictQueryAbuttingNotConflict 复现/回归：相接窗口不应被冲突查询
// 视为冲突（按业务要求"时间端点相接应可连续"）。
// 覆盖 Create、FindConflictsPublic 与 ImpactConflicts 三条路径。
func TestOutageConflictQueryAbuttingNotConflict(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toApproved(t)
	outageSvc := NewOutageService(f.env)

	// win1 = [25h, 29h]
	win1 := &domain.OutageWindow{
		ProjectID: f.project.ID, SegmentID: f.segment.ID,
		PlannedStart: testutil.BaseTime.Add(25 * time.Hour),
		PlannedEnd:   testutil.BaseTime.Add(29 * time.Hour),
	}
	must(t, outageSvc.Create(ctx, win1, testActor))

	// win2 = [29h, 33h]，与 win1 首尾相接（win1.End == win2.Start）
	win2 := &domain.OutageWindow{
		ProjectID: f.project.ID, SegmentID: f.segment.ID,
		PlannedStart: testutil.BaseTime.Add(29 * time.Hour),
		PlannedEnd:   testutil.BaseTime.Add(33 * time.Hour),
	}
	must(t, outageSvc.Create(ctx, win2, testActor))

	// 只读冲突查询：win2 的区间内不应报告 win1 为冲突（仅相接，不重叠）。
	conflicts, err := outageSvc.FindConflictsPublic(ctx, win2.SegmentID, win2.PlannedStart, win2.PlannedEnd, win2.ID)
	must(t, err)
	for _, c := range conflicts {
		if c.WindowID == win1.ID {
			t.Fatalf("相接窗口 win1 被冲突查询误判为冲突: %+v", c)
		}
	}

	// 专题查询：项目影响冲突中的窗口冲突不应包含相接的 win1/win2。
	report, err := NewQueryService(f.env).ImpactConflicts(ctx, f.project.ID)
	must(t, err)
	for _, c := range report.WindowConflicts {
		if c.WindowID == win1.ID || c.WindowID == win2.ID {
			t.Fatalf("相接窗口被影响冲突查询误判为冲突: %+v", c)
		}
	}
}
