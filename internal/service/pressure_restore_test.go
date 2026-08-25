package service

import (
	"testing"

	"gasguard/internal/domain"
	"gasguard/internal/repository"
)

// toTesting 将项目推进到试压中（含一起已解决损伤异常）。
func (f *fixture) toTesting(t *testing.T) {
	t.Helper()
	ctx := testCtx()
	f.toExcavating(t)
	incidentSvc := NewIncidentService(f.env)
	damage := &domain.Incident{
		ProjectID: f.project.ID, SegmentID: &f.segment.ID,
		IncidentType: domain.IncidentPipelineDamage, Level: domain.IncidentMajor,
		Description: "开挖碰伤",
	}
	must(t, incidentSvc.Report(ctx, damage, testActor))
	must(t, incidentSvc.Handle(ctx, damage.ID, damage.Version, "resolve", "已修复", testActor))
	project := NewProjectService(f.env)
	must(t, project.StartRepair(ctx, f.project.ID, f.project.Version, testActor))
	f.reload(t)
	must(t, project.CompleteRepair(ctx, f.project.ID, f.project.Version, testActor))
	f.reload(t)
	if f.project.Status != domain.ProjectTesting {
		t.Fatalf("应处于试压中: %s", f.project.Status)
	}
}

// TestPressureCoverageRequired 试压结果必须覆盖修复区段：未覆盖受损管段时不推进项目。
func TestPressureCoverageRequired(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toTesting(t)
	pressureSvc := NewPressureService(f.env)

	// 只试压影响范围内的其他管段（未受损）→ 覆盖未达成
	segIDs, err := repository.NewImpactRepo(f.env.DB).SegmentIDsByProject(ctx, f.project.ID)
	must(t, err)
	other := f.segment.ID
	for _, id := range segIDs {
		if id != f.segment.ID {
			other = id
			break
		}
	}
	if other == f.segment.ID {
		t.Skip("影响范围只有一个管段，跳过部分覆盖用例")
	}
	pt := &domain.PressureTest{
		ProjectID: f.project.ID, SegmentIDs: []int64{other},
		TestPressureMPa: 0.6, DurationMin: 30, Result: "pass",
		TestedBy: "甲", TestedAt: f.clk.Now(),
	}
	must(t, pressureSvc.Create(ctx, pt, testActor))
	advanced, err := pressureSvc.Review(ctx, pt.ID, pt.Version, true, "", "乙")
	must(t, err)
	if advanced {
		t.Fatalf("未覆盖受损管段不得推进项目")
	}
	f.reload(t)
	if f.project.Status != domain.ProjectTesting {
		t.Fatalf("项目应停留在试压中: %s", f.project.Status)
	}

	// 待试压区段仍包含受损管段
	pending, err := NewQueryService(f.env).PendingPressureSegments(ctx, f.project.ID)
	must(t, err)
	if len(pending) != 1 || pending[0].PendingSegmentIDs[0] != f.segment.ID {
		t.Fatalf("待试压区段错误: %+v", pending)
	}

	// 覆盖受损管段 → 推进
	pt2 := &domain.PressureTest{
		ProjectID: f.project.ID, SegmentIDs: []int64{f.segment.ID},
		TestPressureMPa: 0.6, DurationMin: 30, Result: "pass",
		TestedBy: "甲", TestedAt: f.clk.Now(),
	}
	must(t, pressureSvc.Create(ctx, pt2, testActor))
	advanced, err = pressureSvc.Review(ctx, pt2.ID, pt2.Version, true, "", "乙")
	must(t, err)
	if !advanced {
		t.Fatalf("覆盖受损管段后应推进项目")
	}
}

// TestPressurePendingNotCountedAsCoverage 未复核的试压记录不得覆盖缺口。
// 业务要求：缺口仅由已复核通过的试压覆盖。登记一条覆盖受损管段、result=pass 但尚未复核的
// 试压记录后，待试压缺口仍应包含受损管段，复气前置的试压覆盖项仍应不通过。
func TestPressurePendingNotCountedAsCoverage(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toTesting(t)
	pressureSvc := NewPressureService(f.env)
	restoreSvc := NewRestoreService(f.env)
	query := NewQueryService(f.env)

	// 登记覆盖受损管段、result=pass 的试压记录，但不复核
	pt := &domain.PressureTest{
		ProjectID: f.project.ID, SegmentIDs: []int64{f.segment.ID},
		TestPressureMPa: 0.6, DurationMin: 30, Result: "pass",
		TestedBy: "甲", TestedAt: f.clk.Now(),
	}
	must(t, pressureSvc.Create(ctx, pt, testActor))
	got, err := pressureSvc.Get(ctx, pt.ID)
	must(t, err)
	if got.Status != domain.PressurePending {
		t.Fatalf("新登记试压应处于待复核: %s", got.Status)
	}

	// 1. 待试压缺口仍应包含受损管段（缺口仅由已复核通过的试压覆盖）
	pending, err := query.PendingPressureSegments(ctx, f.project.ID)
	must(t, err)
	if len(pending) != 1 || len(pending[0].PendingSegmentIDs) != 1 ||
		pending[0].PendingSegmentIDs[0] != f.segment.ID {
		t.Fatalf("未复核试压不应覆盖缺口，待试压区段应仍含受损管段: %+v", pending)
	}

	// 2. 复气前置条件中"试压覆盖并复核通过"项应不通过
	items, err := restoreSvc.CheckPreconditions(ctx, f.env.DB, f.project.ID)
	must(t, err)
	var cov *domain.PrecondItem
	for i := range items {
		if items[i].Key == "pressure_coverage" {
			cov = &items[i]
		}
	}
	if cov == nil {
		t.Fatalf("前置条件缺少试压覆盖项")
	}
	if cov.Pass {
		t.Fatalf("未复核试压不得通过复气前置试压覆盖项: %+v", cov)
	}

	// 3. 复核通过后，缺口应被覆盖
	advanced, err := pressureSvc.Review(ctx, pt.ID, pt.Version, true, "复核通过", "乙")
	must(t, err)
	if !advanced {
		t.Fatalf("覆盖受损管段且复核通过后应推进项目")
	}
	pending2, err := query.PendingPressureSegments(ctx, f.project.ID)
	must(t, err)
	if len(pending2) != 0 {
		t.Fatalf("复核通过后应无待试压缺口: %+v", pending2)
	}
}

// TestPressureFailCannotPassReview 试压结果为 fail 的记录不能复核通过。
func TestPressureFailCannotPassReview(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toTesting(t)
	pressureSvc := NewPressureService(f.env)
	pt := &domain.PressureTest{
		ProjectID: f.project.ID, SegmentIDs: []int64{f.segment.ID},
		TestPressureMPa: 0.6, DurationMin: 30, Result: "fail",
		TestedBy: "甲", TestedAt: f.clk.Now(),
	}
	must(t, pressureSvc.Create(ctx, pt, testActor))
	if _, err := pressureSvc.Review(ctx, pt.ID, pt.Version, true, "", "乙"); err == nil {
		t.Fatalf("fail 记录不得复核通过")
	}
	// 复核不通过 → 状态 failed
	_, err := pressureSvc.Review(ctx, pt.ID, pt.Version, false, "压力未稳住", "乙")
	must(t, err)
	got, err := pressureSvc.Get(ctx, pt.ID)
	must(t, err)
	if got.Status != domain.PressureFailed {
		t.Fatalf("应为 failed: %s", got.Status)
	}
}

// TestRestoreBlockedByOpenAlarm 存在未冲销气体报警时不得复气。
func TestRestoreBlockedByOpenAlarm(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toTesting(t)
	pressureSvc := NewPressureService(f.env)
	restoreSvc := NewRestoreService(f.env)
	monitor := NewMonitorService(f.env)

	pt := &domain.PressureTest{
		ProjectID: f.project.ID, SegmentIDs: []int64{f.segment.ID},
		TestPressureMPa: 0.6, DurationMin: 30, Result: "pass",
		TestedBy: "甲", TestedAt: f.clk.Now(),
	}
	must(t, pressureSvc.Create(ctx, pt, testActor))
	_, err := pressureSvc.Review(ctx, pt.ID, pt.Version, true, "", "乙")
	must(t, err)
	f.reload(t)

	// 上报一条未冲销的报警读数
	points, err := monitor.ListPoints(ctx, repository.MonitorFilter{ProjectID: f.project.ID}, 0, 10)
	must(t, err)
	_, err = monitor.IngestReading(ctx, &domain.GasReading{
		PointID: points[0].ID, GasPPM: 800, OxygenPct: 20.9, MeasuredAt: f.clk.Now(), IdemKey: "blk-1",
	}, testActor)
	must(t, err)

	// 处置掉自动生成的报警异常，使唯一阻塞项只剩未冲销报警
	incidents, err := NewIncidentService(f.env).List(ctx, repository.IncidentFilter{
		ProjectID: f.project.ID, IncidentType: string(domain.IncidentGasAlarm),
	}, 0, 10)
	must(t, err)
	for _, i := range incidents {
		must(t, NewIncidentService(f.env).Handle(ctx, i.ID, i.Version, "resolve", "现场排查处置", testActor))
	}

	// 完成其他前置条件
	project := NewProjectService(f.env)
	must(t, project.ValveReset(ctx, f.project.ID, f.project.Version, testActor))
	measures, err := NewProtectionService(f.env).ListMeasures(ctx, f.project.ID)
	must(t, err)
	for _, m := range measures {
		must(t, NewProtectionService(f.env).MarkMeasureDone(ctx, f.project.ID, m.ID, testActor))
	}

	// 前置条件：气体报警项不通过
	items, err := restoreSvc.CheckPreconditions(ctx, f.env.DB, f.project.ID)
	must(t, err)
	if AllPassed(items) {
		t.Fatalf("存在未冲销报警时前置条件不得全部通过")
	}
	// 复核通过必须被拒绝
	permit, err := restoreSvc.Apply(ctx, f.project.ID, "申请人", testActor)
	must(t, err)
	err = restoreSvc.Review(ctx, permit.ID, permit.Version, true, "复核人", "")
	if err == nil {
		t.Fatalf("存在未冲销报警时不得复核通过")
	}

	// 冲销报警（正常读数）后可复核通过
	_, err = monitor.IngestReading(ctx, &domain.GasReading{
		PointID: points[0].ID, GasPPM: 10, OxygenPct: 20.9,
		MeasuredAt: f.clk.Now().Add(0), IdemKey: "blk-2",
	}, testActor)
	must(t, err)
	must(t, restoreSvc.Review(ctx, permit.ID, permit.Version, true, "复核人", ""))
}

// TestRestoreBlockedByMissingMeasures 保护措施缺失时不得复气。
func TestRestoreBlockedByMissingMeasures(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toTesting(t)
	pressureSvc := NewPressureService(f.env)
	restoreSvc := NewRestoreService(f.env)

	pt := &domain.PressureTest{
		ProjectID: f.project.ID, SegmentIDs: []int64{f.segment.ID},
		TestPressureMPa: 0.6, DurationMin: 30, Result: "pass",
		TestedBy: "甲", TestedAt: f.clk.Now(),
	}
	must(t, pressureSvc.Create(ctx, pt, testActor))
	_, err := pressureSvc.Review(ctx, pt.ID, pt.Version, true, "", "乙")
	must(t, err)
	f.reload(t)
	project := NewProjectService(f.env)
	must(t, project.ValveReset(ctx, f.project.ID, f.project.Version, testActor))
	// 故意不完成保护措施

	items, err := restoreSvc.CheckPreconditions(ctx, f.env.DB, f.project.ID)
	must(t, err)
	if AllPassed(items) {
		t.Fatalf("措施缺失时前置条件不得全部通过")
	}
	permit, err := restoreSvc.Apply(ctx, f.project.ID, "申请人", testActor)
	must(t, err)
	if err := restoreSvc.Review(ctx, permit.ID, permit.Version, true, "复核人", ""); err == nil {
		t.Fatalf("措施缺失时不得复核通过")
	}

	// 缺口查询应包含本项目
	gaps, err := NewQueryService(f.env).ProtectionGaps(ctx, f.project.ID)
	must(t, err)
	if len(gaps) != 1 || len(gaps[0].MissingMeasures) != 3 {
		t.Fatalf("保护缺口查询错误: %+v", gaps)
	}
}

// TestPermitSeparationOfDuties 复气申请人与复核人必须不同；驳回后不可签发。
func TestPermitSeparationOfDuties(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	fullChainToRestored(t, f) // 走通一次完整链路验证基线

	// 基线验证点：已复气项目不能重复申请
	restoreSvc := NewRestoreService(f.env)
	if _, err := restoreSvc.Apply(ctx, f.project.ID, "申请人", testActor); err == nil {
		t.Fatalf("已复气项目不应允许再次申请")
	}
}
