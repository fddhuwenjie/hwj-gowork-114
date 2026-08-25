package service

import (
	"testing"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/repository"
	"gasguard/internal/testutil"
)

// TestFullChain 覆盖完整业务链：
// 建档→备案→影响计算→审批冻结→停气→交底→监测→开挖→异常→修复试压→阀门复位→复气复核→签发→关闭，
// 并校验每一步状态、快照与冻结约束。
func TestFullChain(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	project := NewProjectService(f.env)
	monitor := NewMonitorService(f.env)
	incidentSvc := NewIncidentService(f.env)
	pressureSvc := NewPressureService(f.env)
	restoreSvc := NewRestoreService(f.env)
	outageSvc := NewOutageService(f.env)
	network := NewNetworkService(f.env)

	// 1. 备案
	must(t, project.File(ctx, f.project.ID, f.project.Version, testActor))
	f.reload(t)
	if f.project.Status != domain.ProjectFiled {
		t.Fatalf("备案失败: %s", f.project.Status)
	}

	// 2. 影响计算 + 审批冻结
	f.toApproved(t)
	if f.project.ProtectionPlanID == nil || *f.project.ProtectionPlanID != f.plan.ID {
		t.Fatalf("保护方案未冻结到项目")
	}
	// 冻结后不可重算影响
	if _, err := project.ComputeImpact(ctx, f.project.ID, testActor); err != domain.ErrFrozen {
		t.Fatalf("冻结后重算影响应返回 ErrFrozen，实际: %v", err)
	}
	// 保护措施已实例化
	measures, err := NewProtectionService(f.env).ListMeasures(ctx, f.project.ID)
	must(t, err)
	if len(measures) != 3 {
		t.Fatalf("保护措施实例化数量错误: %d", len(measures))
	}

	// 3. 停气窗口计划与确认（与方案启用同事务）
	win := &domain.OutageWindow{
		ProjectID: f.project.ID, SegmentID: f.segment.ID,
		PlannedStart: testutil.BaseTime.Add(25 * time.Hour),
		PlannedEnd:   testutil.BaseTime.Add(29 * time.Hour),
	}
	must(t, outageSvc.Create(ctx, win, testActor))
	must(t, outageSvc.Confirm(ctx, win.ID, win.Version, testActor))

	// 4. 交底（幂等确认）
	f.toBriefed(t)

	// 5. 监测点 + 正常读数
	f.toExcavating(t)
	points, err := monitor.ListPoints(ctx, repository.MonitorFilter{ProjectID: f.project.ID}, 0, 10)
	must(t, err)
	if len(points) != 1 {
		t.Fatalf("监测点数量错误: %d", len(points))
	}
	point := points[0]
	res, err := monitor.IngestReading(ctx, &domain.GasReading{
		PointID: point.ID, GasPPM: 30, OxygenPct: 20.9, MeasuredAt: f.clk.Now(),
	}, testActor)
	must(t, err)
	if res.Reading.Status != domain.ReadingNormal || res.Reading.IsLate {
		t.Fatalf("正常读数判定错误: %+v", res.Reading)
	}

	// 6. 管线损伤异常 → 处置闭环
	damage := &domain.Incident{
		ProjectID: f.project.ID, SegmentID: &f.segment.ID,
		IncidentType: domain.IncidentPipelineDamage, Level: domain.IncidentMajor,
		Description: "第三方开挖碰伤管段防腐层",
	}
	must(t, incidentSvc.Report(ctx, damage, testActor))
	must(t, incidentSvc.Handle(ctx, damage.ID, damage.Version, "start", "", testActor))
	damage, _ = incidentSvc.Get(ctx, damage.ID)
	must(t, incidentSvc.Handle(ctx, damage.ID, damage.Version, "resolve", "已打磨修补并检测合格", testActor))

	// 7. 修复 → 试压
	must(t, project.StartRepair(ctx, f.project.ID, f.project.Version, testActor))
	f.reload(t)
	must(t, project.CompleteRepair(ctx, f.project.ID, f.project.Version, testActor))
	f.reload(t)
	if f.project.Status != domain.ProjectTesting {
		t.Fatalf("应进入试压中: %s", f.project.Status)
	}

	// 待试压区段查询应包含受损管段
	pending, err := NewQueryService(f.env).PendingPressureSegments(ctx, f.project.ID)
	must(t, err)
	if len(pending) != 1 || len(pending[0].PendingSegmentIDs) != 1 {
		t.Fatalf("待试压区段查询错误: %+v", pending)
	}

	// 8. 试压登记与复核（覆盖受损管段 → 同事务推进复气复核）
	pt := &domain.PressureTest{
		ProjectID: f.project.ID, SegmentIDs: []int64{f.segment.ID},
		TestPressureMPa: 0.6, DurationMin: 30, Medium: "air",
		Result: "pass", TestedBy: "试压员甲", TestedAt: f.clk.Now(),
	}
	must(t, pressureSvc.Create(ctx, pt, testActor))
	advanced, err := pressureSvc.Review(ctx, pt.ID, pt.Version, true, "复核通过", "试压复核员")
	must(t, err)
	if !advanced {
		t.Fatalf("试压覆盖达成应推进项目进入复气复核")
	}
	f.reload(t)
	if f.project.Status != domain.ProjectRestoreReview {
		t.Fatalf("项目应处于复气复核: %s", f.project.Status)
	}

	// 9. 阀门先关后开，验证复位校验
	must(t, network.TransitValveStatus(ctx, f.valve.ID, f.valve.Version, domain.ValveClosed, testActor))
	if err := project.ValveReset(ctx, f.project.ID, f.project.Version, testActor); err == nil {
		t.Fatalf("阀门未复位时不应通过复位校验")
	}
	v, _ := network.GetValve(ctx, f.valve.ID)
	must(t, network.TransitValveStatus(ctx, v.ID, v.Version, domain.ValveOpen, testActor))
	must(t, project.ValveReset(ctx, f.project.ID, f.project.Version, testActor))

	// 10. 完成保护措施
	for _, m := range measures {
		must(t, NewProtectionService(f.env).MarkMeasureDone(ctx, f.project.ID, m.ID, testActor))
	}

	// 11. 复气前置条件全部通过
	items, err := restoreSvc.CheckPreconditions(ctx, f.env.DB, f.project.ID)
	must(t, err)
	if !AllPassed(items) {
		t.Fatalf("前置条件应全部通过: %+v", items)
	}

	// 12. 申请 → 复核（申请人≠复核人）→ 签发
	permit, err := restoreSvc.Apply(ctx, f.project.ID, "申请人甲", testActor)
	must(t, err)
	if err := restoreSvc.Review(ctx, permit.ID, permit.Version, true, "申请人甲", ""); err != domain.ErrPermitActor {
		t.Fatalf("申请人与复核人相同应被拒绝，实际: %v", err)
	}
	must(t, restoreSvc.Review(ctx, permit.ID, permit.Version, true, "复核人乙", "同意复气"))
	permit, _ = restoreSvc.Get(ctx, permit.ID)
	must(t, restoreSvc.Issue(ctx, permit.ID, permit.Version, testActor))
	f.reload(t)
	if f.project.Status != domain.ProjectRestored {
		t.Fatalf("签发后项目应为已复气: %s", f.project.Status)
	}

	// 13. 关闭项目
	must(t, project.Close(ctx, f.project.ID, f.project.Version, testActor))

	// 14. 快照验证：项目状态变化全程留痕
	snaps, err := repository.NewSnapshotRepo(f.env.DB).List(ctx, repository.SnapshotFilter{
		EntityType: "project", EntityID: f.project.ID,
	}, 0, 100)
	must(t, err)
	if len(snaps) < 8 {
		t.Fatalf("项目快照数量不足: %d", len(snaps))
	}
	triggers := map[string]bool{}
	for _, s := range snaps {
		triggers[s.Trigger] = true
	}
	for _, want := range []string{"project.approve", "project.briefed", "project.restored"} {
		if !triggers[want] {
			t.Fatalf("缺少快照触发点: %s", want)
		}
	}
}

// TestApproveRollback 审批事务回滚：规则版本含重复措施名导致措施实例化唯一约束失败，
// 项目状态、影响冻结与临期作业必须整体回滚。
func TestApproveRollback(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	protection := NewProtectionService(f.env)
	project := NewProjectService(f.env)

	// 含重复措施名的规则版本（创建时合法，实例化时触发唯一约束）
	rv, err := protection.CreateRuleVersion(ctx, f.plan.ID, []string{"重复措施", "重复措施"}, testActor)
	must(t, err)
	must(t, protection.ActivateRuleVersion(ctx, rv.ID, testActor))

	must(t, project.File(ctx, f.project.ID, f.project.Version, testActor))
	if _, err := project.ComputeImpact(ctx, f.project.ID, testActor); err != nil {
		t.Fatalf("影响计算失败: %v", err)
	}
	f.reload(t)

	err = project.Approve(ctx, f.project.ID, f.project.Version, rv.ID, domain.RiskHigh, testActor)
	if err == nil {
		t.Fatalf("重复措施应导致审批失败")
	}
	// 回滚验证：项目仍为已备案、影响未冻结、无临期作业
	f.reload(t)
	if f.project.Status != domain.ProjectFiled || f.project.ImpactFrozen {
		t.Fatalf("审批回滚失败: status=%s frozen=%v", f.project.Status, f.project.ImpactFrozen)
	}
	jobs, err := repository.NewJobRepo(f.env.DB).List(ctx, repository.JobFilter{JobType: domain.JobTypeConstructionDueSoon}, 0, 10)
	must(t, err)
	if len(jobs) != 0 {
		t.Fatalf("回滚后不应存在临期作业: %d", len(jobs))
	}
	measures, err := protection.ListMeasures(ctx, f.project.ID)
	must(t, err)
	if len(measures) != 0 {
		t.Fatalf("回滚后不应存在措施项: %d", len(measures))
	}
}

// TestSealRollback 监测点封存与异常生成同事务：封存版本错误时监测点与异常均不落库。
func TestSealRollback(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toBriefed(t)
	pt := f.createMonitorPoint(t, "MP-SEAL")
	monitor := NewMonitorService(f.env)

	// 版本错误 → 整体失败
	err := monitor.SealPoint(ctx, pt.ID, pt.Version+99, "测试", testActor)
	if err != domain.ErrVersionConflict {
		t.Fatalf("应返回版本冲突，实际: %v", err)
	}
	got, gerr := monitor.GetPoint(ctx, pt.ID)
	must(t, gerr)
	if got.Status != domain.MonitorActive {
		t.Fatalf("封存失败后监测点状态被修改: %s", got.Status)
	}
	incidents, err := NewIncidentService(f.env).List(ctx, repository.IncidentFilter{ProjectID: f.project.ID}, 0, 10)
	must(t, err)
	if len(incidents) != 0 {
		t.Fatalf("封存失败后不应生成异常: %d", len(incidents))
	}

	// 正确版本 → 封存 + 异常同事务成功
	must(t, monitor.SealPoint(ctx, pt.ID, pt.Version, "设备拆除", testActor))
	incidents, err = NewIncidentService(f.env).List(ctx, repository.IncidentFilter{ProjectID: f.project.ID}, 0, 10)
	must(t, err)
	if len(incidents) != 1 || incidents[0].IncidentType != domain.IncidentProtectionMissing {
		t.Fatalf("封存应生成保护措施缺失异常: %+v", incidents)
	}
}

// TestLateReadingAfterPermitIssued 迟到数据不得覆盖已签发许可：
// 许可签发后上报的读数必须标记迟到，且不生成异常、不改变项目状态。
func TestLateReadingAfterPermitIssued(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	fullChainToRestored(t, f)

	// 签发后上报报警浓度读数（推进时钟使接收时间晚于签发时间）
	f.clk.Advance(time.Hour)
	points, err := NewMonitorService(f.env).ListPoints(ctx, repository.MonitorFilter{ProjectID: f.project.ID}, 0, 10)
	must(t, err)
	res, err := NewMonitorService(f.env).IngestReading(ctx, &domain.GasReading{
		PointID: points[0].ID, GasPPM: 999, OxygenPct: 20.9, MeasuredAt: f.clk.Now(),
	}, testActor)
	must(t, err)
	if !res.Reading.IsLate {
		t.Fatalf("许可签发后的读数必须标记迟到")
	}
	// 不生成气体报警异常
	incidents, err := NewIncidentService(f.env).List(ctx, repository.IncidentFilter{
		ProjectID: f.project.ID, IncidentType: string(domain.IncidentGasAlarm),
	}, 0, 10)
	must(t, err)
	if len(incidents) != 0 {
		t.Fatalf("迟到数据不得生成异常: %d", len(incidents))
	}
	// 项目状态不受影响
	f.reload(t)
	if f.project.Status != domain.ProjectRestored {
		t.Fatalf("迟到数据不得改变项目状态: %s", f.project.Status)
	}
}

// fullChainToRestored 将夹具项目推进到已复气（供复用）。
func fullChainToRestored(t *testing.T, f *fixture) {
	t.Helper()
	ctx := testCtx()
	project := NewProjectService(f.env)
	incidentSvc := NewIncidentService(f.env)
	pressureSvc := NewPressureService(f.env)
	restoreSvc := NewRestoreService(f.env)

	f.toExcavating(t)
	damage := &domain.Incident{
		ProjectID: f.project.ID, SegmentID: &f.segment.ID,
		IncidentType: domain.IncidentPipelineDamage, Level: domain.IncidentMajor,
		Description: "碰伤管段",
	}
	must(t, incidentSvc.Report(ctx, damage, testActor))
	must(t, incidentSvc.Handle(ctx, damage.ID, damage.Version, "resolve", "已修复", testActor))
	must(t, project.StartRepair(ctx, f.project.ID, f.project.Version, testActor))
	f.reload(t)
	must(t, project.CompleteRepair(ctx, f.project.ID, f.project.Version, testActor))
	f.reload(t)
	pt := &domain.PressureTest{
		ProjectID: f.project.ID, SegmentIDs: []int64{f.segment.ID},
		TestPressureMPa: 0.6, DurationMin: 30, Result: "pass",
		TestedBy: "甲", TestedAt: f.clk.Now(),
	}
	must(t, pressureSvc.Create(ctx, pt, testActor))
	_, err := pressureSvc.Review(ctx, pt.ID, pt.Version, true, "", "乙")
	must(t, err)
	f.reload(t)
	must(t, project.ValveReset(ctx, f.project.ID, f.project.Version, testActor))
	measures, err := NewProtectionService(f.env).ListMeasures(ctx, f.project.ID)
	must(t, err)
	for _, m := range measures {
		must(t, NewProtectionService(f.env).MarkMeasureDone(ctx, f.project.ID, m.ID, testActor))
	}
	permit, err := restoreSvc.Apply(ctx, f.project.ID, "申请人", testActor)
	must(t, err)
	must(t, restoreSvc.Review(ctx, permit.ID, permit.Version, true, "复核人", ""))
	permit, _ = restoreSvc.Get(ctx, permit.ID)
	must(t, restoreSvc.Issue(ctx, permit.ID, permit.Version, testActor))
	f.reload(t)
	if f.project.Status != domain.ProjectRestored {
		t.Fatalf("链路推进失败: %s", f.project.Status)
	}
}

// TestSnapshotTimeline 验证快照时间随注入时钟推进（可注入时钟生效）。
func TestSnapshotTimeline(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toApproved(t)
	f.clk.Advance(3 * time.Hour)
	project := NewProjectService(f.env)
	must(t, project.Cancel(ctx, f.project.ID, f.project.Version, testActor))
	snaps, err := repository.NewSnapshotRepo(f.env.DB).List(ctx, repository.SnapshotFilter{
		EntityType: "project", EntityID: f.project.ID,
	}, 0, 100)
	must(t, err)
	if len(snaps) < 2 {
		t.Fatalf("快照数量不足")
	}
	last := snaps[len(snaps)-1]
	want := testutil.BaseTime.Add(3 * time.Hour)
	if !last.TakenAt.Equal(want) {
		t.Fatalf("快照时间应来自注入时钟: got %v want %v", last.TakenAt, want)
	}
}
