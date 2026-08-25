package service

import (
	"context"
	"io"
	"testing"

	"gasguard/internal/clock"
	"gasguard/internal/domain"
	"gasguard/internal/logging"
	"gasguard/internal/testutil"
	"time"
)

func testCtx() context.Context { return context.Background() }

// baseTime 为测试统一基准时刻。
var baseTime = testutil.BaseTime

// newEnv 创建基于真实临时 SQLite 文件的服务环境。
func newEnv(t *testing.T) (*Env, *clock.Fake) {
	t.Helper()
	db, dbPath, clk := testutil.NewDB(t)
	cfg := testutil.TestConfig()
	cfg.DBPath = dbPath
	return NewEnv(db, clk, logging.New(io.Discard, "error"), cfg), clk
}

// fixture 为测试公共夹具：管网设施 + 保护方案 + 施工项目。
type fixture struct {
	env         *Env
	clk         *clock.Fake
	segment     *domain.Segment
	segment2    *domain.Segment
	valve       *domain.Valve
	plan        *domain.ProtectionPlan
	ruleVersion *domain.RuleVersion
	project     *domain.Project
}

const testActor = "测试员"

// setupBase 搭建基础夹具：管段、阀门、保护方案（含启用版本）、施工项目草稿。
func setupBase(t *testing.T) *fixture {
	t.Helper()
	env, clk := newEnv(t)
	f := &fixture{env: env, clk: clk}
	ctx := testCtx()

	network := NewNetworkService(env)
	f.segment = &domain.Segment{
		Code: "SEG-001", Name: "人民路中压段", Material: "steel", DiameterMM: 300,
		PressureLevel: "medium", Region: "浦东",
		StartLng: 120.999, StartLat: 30.999, EndLng: 121.001, EndLat: 31.001,
		LengthM: 250, BuriedDepthM: 1.2,
	}
	must(t, network.CreateSegment(ctx, f.segment, testActor))

	f.segment2 = &domain.Segment{
		Code: "SEG-002", Name: "人民路中压东段", Material: "steel", DiameterMM: 300,
		PressureLevel: "medium", Region: "浦东",
		StartLng: 121.001, StartLat: 31.001, EndLng: 121.003, EndLat: 31.002,
		LengthM: 300, BuriedDepthM: 1.2,
	}
	must(t, network.CreateSegment(ctx, f.segment2, testActor))

	adjID := f.segment2.ID
	f.valve = &domain.Valve{
		Code: "V-001", SegmentID: f.segment.ID, AdjacentSegmentID: &adjID,
		Name: "人民路1号阀", ValveType: "ball",
	}
	must(t, network.CreateValve(ctx, f.valve, testActor))

	protection := NewProtectionService(env)
	f.plan = &domain.ProtectionPlan{Code: "PP-STD", Name: "标准第三方施工保护方案"}
	must(t, protection.CreatePlan(ctx, f.plan, testActor))
	rv, err := protection.CreateRuleVersion(ctx, f.plan.ID, []string{"硬隔离围挡", "人工旁站监护", "探管复测"}, testActor)
	must(t, err)
	f.ruleVersion = rv
	must(t, protection.ActivateRuleVersion(ctx, rv.ID, testActor))

	project := NewProjectService(env)
	f.project = &domain.Project{
		Code: "PRJ-001", Name: "道路改造开挖", Contractor: "市政一建",
		Address: "人民路100号", Lng: 121.0, Lat: 31.0, RadiusM: 200,
		RiskLevel: domain.RiskHigh,
		StartAt:   testutil.BaseTime.Add(24 * time.Hour),
		EndAt:     testutil.BaseTime.Add(72 * time.Hour),
	}
	must(t, project.Create(ctx, f.project, testActor))
	return f
}

// toApproved 推进到已审批（影响计算 + 审批冻结），已审批时跳过。
func (f *fixture) toApproved(t *testing.T) {
	t.Helper()
	f.reload(t)
	if f.project.ImpactFrozen {
		return
	}
	project := NewProjectService(f.env)
	if f.project.Status == domain.ProjectDraft {
		must(t, project.File(testCtx(), f.project.ID, f.project.Version, testActor))
		f.reload(t)
	}
	impacts, err := project.ComputeImpact(testCtx(), f.project.ID, testActor)
	must(t, err)
	if len(impacts) == 0 {
		t.Fatalf("影响区段为空")
	}
	f.reload(t)
	must(t, project.Approve(testCtx(), f.project.ID, f.project.Version, f.ruleVersion.ID, domain.RiskHigh, testActor))
	f.reload(t)
	if f.project.Status != domain.ProjectApproved || !f.project.ImpactFrozen {
		t.Fatalf("审批冻结失败: %+v", f.project)
	}
}

// toBriefed 推进到已交底，已交底时跳过。
func (f *fixture) toBriefed(t *testing.T) {
	t.Helper()
	f.toApproved(t)
	f.reload(t)
	if f.project.Status == domain.ProjectBriefed {
		return
	}
	briefing := NewBriefingService(f.env)
	b := &domain.SiteBriefing{ProjectID: f.project.ID, BriefedBy: testActor, Content: "管线位置与保护要求交底"}
	must(t, briefing.Create(testCtx(), b, testActor))
	_, err := briefing.Confirm(testCtx(), b.ID, f.project.Version, "idem-brief-1", testActor)
	must(t, err)
	f.reload(t)
	if f.project.Status != domain.ProjectBriefed {
		t.Fatalf("交底后状态异常: %s", f.project.Status)
	}
}

// toExcavating 推进到开挖中（布设监测点 + 开挖确认）。
func (f *fixture) toExcavating(t *testing.T) {
	t.Helper()
	f.toBriefed(t)
	f.createMonitorPoint(t, "MP-001")
	project := NewProjectService(f.env)
	dup, err := project.ExcavationConfirm(testCtx(), f.project.ID, f.project.Version, "idem-exc-1", testActor)
	must(t, err)
	if dup {
		t.Fatalf("首次开挖确认不应判定为重复")
	}
	f.reload(t)
	if f.project.Status != domain.ProjectExcavating {
		t.Fatalf("开挖确认后状态异常: %s", f.project.Status)
	}
}

// createMonitorPoint 布设覆盖施工全过程的监测点。
func (f *fixture) createMonitorPoint(t *testing.T, code string) *domain.MonitorPoint {
	t.Helper()
	monitor := NewMonitorService(f.env)
	pt := &domain.MonitorPoint{
		Code: code, ProjectID: f.project.ID, SegmentID: f.segment.ID, PointType: "gas",
		EffectiveFrom: testutil.BaseTime.Add(12 * time.Hour),
		EffectiveTo:   testutil.BaseTime.Add(96 * time.Hour),
	}
	must(t, monitor.CreatePoint(testCtx(), pt, testActor))
	return pt
}

// reload 重新加载项目。
func (f *fixture) reload(t *testing.T) {
	t.Helper()
	p, err := NewProjectService(f.env).Get(testCtx(), f.project.ID)
	must(t, err)
	f.project = p
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("操作失败: %v", err)
	}
}
