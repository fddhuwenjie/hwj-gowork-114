package service

import (
	"testing"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/httpx"
	"gasguard/internal/testutil"
)

// TestOutageConflictSameSegment 同管段时间重叠的停气窗口必须被拒绝。
func TestOutageConflictSameSegment(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toApproved(t)
	outageSvc := NewOutageService(f.env)

	win1 := &domain.OutageWindow{
		ProjectID: f.project.ID, SegmentID: f.segment.ID,
		PlannedStart: testutil.BaseTime.Add(25 * time.Hour),
		PlannedEnd:   testutil.BaseTime.Add(29 * time.Hour),
	}
	must(t, outageSvc.Create(ctx, win1, testActor))

	// 重叠（25-29 vs 28-32）
	win2 := &domain.OutageWindow{
		ProjectID: f.project.ID, SegmentID: f.segment.ID,
		PlannedStart: testutil.BaseTime.Add(28 * time.Hour),
		PlannedEnd:   testutil.BaseTime.Add(32 * time.Hour),
	}
	err := outageSvc.Create(ctx, win2, testActor)
	assertConflict(t, err)

	// 首尾相接不算重叠（25-29 vs 29-33）
	win3 := &domain.OutageWindow{
		ProjectID: f.project.ID, SegmentID: f.segment.ID,
		PlannedStart: testutil.BaseTime.Add(29 * time.Hour),
		PlannedEnd:   testutil.BaseTime.Add(33 * time.Hour),
	}
	must(t, outageSvc.Create(ctx, win3, testActor))
}

// TestOutageConflictAdjacentSegment 通过阀门相邻的管段上的重叠窗口同样冲突。
func TestOutageConflictAdjacentSegment(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toApproved(t)
	outageSvc := NewOutageService(f.env)

	// segment2 与 segment 通过阀门 V-001 相邻；需先让 segment2 也在影响范围内
	// 项目半径 200m，segment2 距离超过 200m，需新建近距离管段与阀门。
	network := NewNetworkService(f.env)
	nearSeg := &domain.Segment{
		Code: "SEG-NEAR", Name: "相邻支管", Material: "PE", DiameterMM: 160,
		PressureLevel: "medium", Region: "浦东",
		StartLng: 121.0, StartLat: 31.0005, EndLng: 121.0008, EndLat: 31.0008,
		LengthM: 100, BuriedDepthM: 1.0,
	}
	must(t, network.CreateSegment(ctx, nearSeg, testActor))
	adjID := nearSeg.ID
	nearValve := &domain.Valve{
		Code: "V-NEAR", SegmentID: f.segment.ID, AdjacentSegmentID: &adjID, Name: "相邻联络阀",
	}
	must(t, network.CreateValve(ctx, nearValve, testActor))
	// 重算影响使新管段纳入（需在冻结前）——本项目已冻结，改用新项目验证相邻冲突
	projectSvc := NewProjectService(f.env)
	p2 := &domain.Project{
		Code: "PRJ-002", Name: "绿化深翻", Contractor: "园林公司",
		Lng: 121.0004, Lat: 31.0006, RadiusM: 200,
		RiskLevel: domain.RiskMedium,
		StartAt:   testutil.BaseTime.Add(24 * time.Hour),
		EndAt:     testutil.BaseTime.Add(72 * time.Hour),
	}
	must(t, projectSvc.Create(ctx, p2, testActor))
	must(t, projectSvc.File(ctx, p2.ID, p2.Version, testActor))
	impacts, err := projectSvc.ComputeImpact(ctx, p2.ID, testActor)
	must(t, err)
	if len(impacts) == 0 {
		t.Fatalf("新项目影响区段为空")
	}
	p2, _ = projectSvc.Get(ctx, p2.ID)
	must(t, projectSvc.Approve(ctx, p2.ID, p2.Version, f.ruleVersion.ID, domain.RiskMedium, testActor))

	// 项目1在 segment 上的窗口
	win1 := &domain.OutageWindow{
		ProjectID: f.project.ID, SegmentID: f.segment.ID,
		PlannedStart: testutil.BaseTime.Add(25 * time.Hour),
		PlannedEnd:   testutil.BaseTime.Add(29 * time.Hour),
	}
	must(t, outageSvc.Create(ctx, win1, testActor))

	// 项目2在相邻 segment（f.segment 经 V-NEAR 与 nearSeg 相邻，
	// 项目2影响范围含 f.segment 与 nearSeg）安排重叠窗口 → 冲突
	win2 := &domain.OutageWindow{
		ProjectID: p2.ID, SegmentID: nearSeg.ID,
		PlannedStart: testutil.BaseTime.Add(26 * time.Hour),
		PlannedEnd:   testutil.BaseTime.Add(30 * time.Hour),
	}
	err = outageSvc.Create(ctx, win2, testActor)
	assertConflict(t, err)
	if ae, ok := err.(*httpx.APIError); ok {
		if ae.Details == nil {
			t.Fatalf("冲突错误应携带明细")
		}
	}
}

// TestOutageConfirmTransactional 确认窗口时若方案未启用，应同事务启用方案与规则版本。
func TestOutageConfirmTransactional(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toApproved(t)

	// 人为制造"方案未启用"场景：新建另一个方案并启用其版本，
	// 项目绑定的 f.ruleVersion 因此被退役，确认时应同事务重新启用
	protection := NewProtectionService(f.env)
	plan2 := &domain.ProtectionPlan{Code: "PP-BAK", Name: "备用方案"}
	must(t, protection.CreatePlan(ctx, plan2, testActor))
	rv2, err := protection.CreateRuleVersion(ctx, plan2.ID, []string{"围挡"}, testActor)
	must(t, err)
	must(t, protection.ActivateRuleVersion(ctx, rv2.ID, testActor))

	// 确认窗口：项目绑定的是 f.plan/f.ruleVersion（当前 f.plan 仍为 active，
	// f.ruleVersion 已被 rv2 激活动作退役）→ 确认时应同事务重新启用
	outageSvc := NewOutageService(f.env)
	win := &domain.OutageWindow{
		ProjectID: f.project.ID, SegmentID: f.segment.ID,
		PlannedStart: testutil.BaseTime.Add(25 * time.Hour),
		PlannedEnd:   testutil.BaseTime.Add(29 * time.Hour),
	}
	must(t, outageSvc.Create(ctx, win, testActor))
	must(t, outageSvc.Confirm(ctx, win.ID, win.Version, testActor))

	// 验证规则版本被同事务启用
	rv, err := NewProtectionService(f.env).ListRuleVersions(ctx, f.plan.ID)
	must(t, err)
	activeFound := false
	for _, v := range rv {
		if v.ID == f.ruleVersion.ID && v.Status == domain.RuleActive {
			activeFound = true
		}
	}
	if !activeFound {
		t.Fatalf("确认窗口应同事务启用项目绑定的规则版本")
	}
	winAfter, err := outageSvc.Get(ctx, win.ID)
	must(t, err)
	if winAfter.Status != domain.OutageConfirmed {
		t.Fatalf("窗口应已确认: %s", winAfter.Status)
	}
}

// TestOutageConfirmConflictRecheck 确认时复查冲突：窗口创建后相邻出现新窗口则确认失败。
func TestOutageConfirmConflictRecheck(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toApproved(t)
	outageSvc := NewOutageService(f.env)

	win1 := &domain.OutageWindow{
		ProjectID: f.project.ID, SegmentID: f.segment.ID,
		PlannedStart: testutil.BaseTime.Add(25 * time.Hour),
		PlannedEnd:   testutil.BaseTime.Add(29 * time.Hour),
	}
	must(t, outageSvc.Create(ctx, win1, testActor))
	win2 := &domain.OutageWindow{
		ProjectID: f.project.ID, SegmentID: f.segment.ID,
		PlannedStart: testutil.BaseTime.Add(30 * time.Hour),
		PlannedEnd:   testutil.BaseTime.Add(34 * time.Hour),
	}
	must(t, outageSvc.Create(ctx, win2, testActor))

	// 手工把 win2 的时间改成与 win1 重叠（绕过创建时校验，模拟并发间隙）
	_, err := f.env.DB.ExecContext(ctx,
		`UPDATE outage_window SET planned_start=?, planned_end=? WHERE id=?`,
		testutil.BaseTime.Add(26*time.Hour).UTC().Format(time.RFC3339Nano),
		testutil.BaseTime.Add(31*time.Hour).UTC().Format(time.RFC3339Nano), win2.ID)
	must(t, err)

	err = outageSvc.Confirm(ctx, win1.ID, win1.Version, testActor)
	assertConflict(t, err)
}

func assertConflict(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatalf("应返回冲突错误")
	}
	ae, ok := err.(*httpx.APIError)
	if !ok {
		t.Fatalf("错误类型应为 APIError: %v", err)
	}
	if ae.Status != 409 {
		t.Fatalf("冲突应返回 409，实际 %d (%v)", ae.Status, err)
	}
}
