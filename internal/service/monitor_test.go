package service

import (
	"testing"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/repository"
)

// TestReadingClassification 验证气体浓度判级边界。
func TestReadingClassification(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toExcavating(t)
	monitor := NewMonitorService(f.env)
	points, err := monitor.ListPoints(ctx, repository.MonitorFilter{ProjectID: f.project.ID}, 0, 10)
	must(t, err)
	point := points[0]

	cases := []struct {
		ppm  float64
		want domain.ReadingStatus
	}{
		{0, domain.ReadingNormal},
		{99.9, domain.ReadingNormal},
		{100, domain.ReadingWarning},
		{499.9, domain.ReadingWarning},
		{500, domain.ReadingAlarm},
		{1200, domain.ReadingAlarm},
	}
	for i, c := range cases {
		res, err := monitor.IngestReading(ctx, &domain.GasReading{
			PointID: point.ID, GasPPM: c.ppm, OxygenPct: 20.9,
			MeasuredAt: f.clk.Now(),
			IdemKey:    "cls-" + string(rune('a'+i)),
		}, testActor)
		must(t, err)
		if res.Reading.Status != c.want {
			t.Fatalf("ppm=%v 判级应为 %s，实际 %s", c.ppm, c.want, res.Reading.Status)
		}
	}
}

// TestReadingLateBoundary 验证迟到判定时间边界（接收-测量差 vs 阈值 10 分钟）。
func TestReadingLateBoundary(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toExcavating(t)
	monitor := NewMonitorService(f.env)
	points, err := monitor.ListPoints(ctx, repository.MonitorFilter{ProjectID: f.project.ID}, 0, 10)
	must(t, err)
	point := points[0]
	now := f.clk.Now()

	// 恰好 10 分钟：不超过阈值，不算迟到
	res, err := monitor.IngestReading(ctx, &domain.GasReading{
		PointID: point.ID, GasPPM: 10, OxygenPct: 20.9,
		MeasuredAt: now.Add(-10 * time.Minute), IdemKey: "late-eq",
	}, testActor)
	must(t, err)
	if res.Reading.IsLate {
		t.Fatalf("恰好等于阈值不应判迟到")
	}

	// 10 分 1 秒：超过阈值，判迟到
	res, err = monitor.IngestReading(ctx, &domain.GasReading{
		PointID: point.ID, GasPPM: 10, OxygenPct: 20.9,
		MeasuredAt: now.Add(-10*time.Minute - time.Second), IdemKey: "late-gt",
	}, testActor)
	must(t, err)
	if !res.Reading.IsLate {
		t.Fatalf("超过阈值应判迟到")
	}
}

// TestAlarmReadingCreatesIncident 非迟到报警读数自动生成异常，且同点不重复生成。
func TestAlarmReadingCreatesIncident(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toExcavating(t)
	monitor := NewMonitorService(f.env)
	points, err := monitor.ListPoints(ctx, repository.MonitorFilter{ProjectID: f.project.ID}, 0, 10)
	must(t, err)
	point := points[0]

	_, err = monitor.IngestReading(ctx, &domain.GasReading{
		PointID: point.ID, GasPPM: 800, OxygenPct: 20.9, MeasuredAt: f.clk.Now(), IdemKey: "alm-1",
	}, testActor)
	must(t, err)
	// 再报一条报警：已有未闭环异常，不重复生成
	_, err = monitor.IngestReading(ctx, &domain.GasReading{
		PointID: point.ID, GasPPM: 900, OxygenPct: 20.9, MeasuredAt: f.clk.Now(), IdemKey: "alm-2",
	}, testActor)
	must(t, err)

	incidents, err := NewIncidentService(f.env).List(ctx, repository.IncidentFilter{
		ProjectID: f.project.ID, IncidentType: string(domain.IncidentGasAlarm),
	}, 0, 10)
	must(t, err)
	if len(incidents) != 1 {
		t.Fatalf("应只生成 1 起气体报警异常，实际 %d", len(incidents))
	}
	if incidents[0].MonitorPointID == nil || *incidents[0].MonitorPointID != point.ID {
		t.Fatalf("异常未关联监测点")
	}
}

// TestLateAlarmNoIncident 迟到报警读数不生成异常。
func TestLateAlarmNoIncident(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toExcavating(t)
	monitor := NewMonitorService(f.env)
	points, err := monitor.ListPoints(ctx, repository.MonitorFilter{ProjectID: f.project.ID}, 0, 10)
	must(t, err)
	point := points[0]

	res, err := monitor.IngestReading(ctx, &domain.GasReading{
		PointID: point.ID, GasPPM: 800, OxygenPct: 20.9,
		MeasuredAt: f.clk.Now().Add(-time.Hour), IdemKey: "late-alm",
	}, testActor)
	must(t, err)
	if !res.Reading.IsLate {
		t.Fatalf("应判迟到")
	}
	incidents, err := NewIncidentService(f.env).List(ctx, repository.IncidentFilter{
		ProjectID: f.project.ID, IncidentType: string(domain.IncidentGasAlarm),
	}, 0, 10)
	must(t, err)
	if len(incidents) != 0 {
		t.Fatalf("迟到读数不得生成异常")
	}
}

// TestReadingIdempotency 幂等键重复上报返回首次结果。
func TestReadingIdempotency(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toExcavating(t)
	monitor := NewMonitorService(f.env)
	points, err := monitor.ListPoints(ctx, repository.MonitorFilter{ProjectID: f.project.ID}, 0, 10)
	must(t, err)
	point := points[0]

	r1, err := monitor.IngestReading(ctx, &domain.GasReading{
		PointID: point.ID, GasPPM: 50, OxygenPct: 20.9, MeasuredAt: f.clk.Now(), IdemKey: "dup-1",
	}, testActor)
	must(t, err)
	if r1.Duplicated {
		t.Fatalf("首次上报不应判定重复")
	}
	r2, err := monitor.IngestReading(ctx, &domain.GasReading{
		PointID: point.ID, GasPPM: 50, OxygenPct: 20.9, MeasuredAt: f.clk.Now(), IdemKey: "dup-1",
	}, testActor)
	must(t, err)
	if !r2.Duplicated || r2.Reading.ID != r1.Reading.ID {
		t.Fatalf("重复上报应返回首次记录: r1=%d r2=%d dup=%v", r1.Reading.ID, r2.Reading.ID, r2.Duplicated)
	}
}

// TestMonitorPointCoverage 监测点生效区间必须覆盖施工工期。
func TestMonitorPointCoverage(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toApproved(t)
	monitor := NewMonitorService(f.env)

	// 生效区间晚于开工时间 → 拒绝
	bad := &domain.MonitorPoint{
		Code: "MP-BAD", ProjectID: f.project.ID, SegmentID: f.segment.ID, PointType: "gas",
		EffectiveFrom: f.project.StartAt.Add(time.Hour),
		EffectiveTo:   f.project.EndAt.Add(24 * time.Hour),
	}
	if err := monitor.CreatePoint(ctx, bad, testActor); err == nil {
		t.Fatalf("生效区间未覆盖工期应被拒绝")
	}

	// 完整覆盖 → 通过
	good := &domain.MonitorPoint{
		Code: "MP-OK", ProjectID: f.project.ID, SegmentID: f.segment.ID, PointType: "gas",
		EffectiveFrom: f.project.StartAt.Add(-time.Hour),
		EffectiveTo:   f.project.EndAt.Add(time.Hour),
	}
	must(t, monitor.CreatePoint(ctx, good, testActor))
}

// TestMonitorPointBoundaryEndpoints 监测点生效区间的首尾时刻恰好等于工期端点时应包含在内。
// 业务要求：工期端点应包含在内（生效区间 ⊇ 施工工期）。
func TestMonitorPointBoundaryEndpoints(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toApproved(t)
	monitor := NewMonitorService(f.env)

	// 首尾时刻恰好等于工期起止：应通过
	exact := &domain.MonitorPoint{
		Code: "MP-EXACT", ProjectID: f.project.ID, SegmentID: f.segment.ID, PointType: "gas",
		EffectiveFrom: f.project.StartAt,
		EffectiveTo:   f.project.EndAt,
	}
	if err := monitor.CreatePoint(ctx, exact, testActor); err != nil {
		t.Fatalf("生效区间首尾等于工期端点应被接受，实际拒绝: %v", err)
	}

	// 起点等于工期开工、终点晚于完工：应通过
	startAligned := &domain.MonitorPoint{
		Code: "MP-START", ProjectID: f.project.ID, SegmentID: f.segment.ID, PointType: "gas",
		EffectiveFrom: f.project.StartAt,
		EffectiveTo:   f.project.EndAt.Add(time.Hour),
	}
	if err := monitor.CreatePoint(ctx, startAligned, testActor); err != nil {
		t.Fatalf("生效起点等于工期开工应被接受，实际拒绝: %v", err)
	}

	// 起点早于工期开工、终点等于完工：应通过
	endAligned := &domain.MonitorPoint{
		Code: "MP-END", ProjectID: f.project.ID, SegmentID: f.segment.ID, PointType: "gas",
		EffectiveFrom: f.project.StartAt.Add(-time.Hour),
		EffectiveTo:   f.project.EndAt,
	}
	if err := monitor.CreatePoint(ctx, endAligned, testActor); err != nil {
		t.Fatalf("生效终点等于工期完工应被接受，实际拒绝: %v", err)
	}
}

// TestExcavationRequiresActiveMonitors 开挖确认时监测点必须全部有效。
func TestExcavationRequiresActiveMonitors(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toBriefed(t)
	monitor := NewMonitorService(f.env)
	pt := f.createMonitorPoint(t, "MP-SEAL-2")

	// 封存监测点后开挖确认应失败
	must(t, monitor.SealPoint(ctx, pt.ID, pt.Version, "拆除", testActor))
	project := NewProjectService(f.env)
	f.reload(t)
	if _, err := project.ExcavationConfirm(ctx, f.project.ID, f.project.Version, "idem-exc-x", testActor); err == nil {
		t.Fatalf("监测点封存后不应允许开挖")
	}
}

// TestExcavationIdempotency 重复开挖确认使用幂等键返回首次结果。
func TestExcavationIdempotency(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toExcavating(t)
	project := NewProjectService(f.env)

	dup, err := project.ExcavationConfirm(ctx, f.project.ID, f.project.Version, "idem-exc-1", testActor)
	must(t, err)
	if !dup {
		t.Fatalf("相同幂等键的重复确认应判定 duplicated")
	}
	f.reload(t)
	if f.project.Status != domain.ProjectExcavating {
		t.Fatalf("重复确认不应改变状态: %s", f.project.Status)
	}
}

// TestGasTrend 异常气体趋势分析。
func TestGasTrend(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toExcavating(t)
	monitor := NewMonitorService(f.env)
	points, err := monitor.ListPoints(ctx, repository.MonitorFilter{ProjectID: f.project.ID}, 0, 10)
	must(t, err)
	point := points[0]
	base := f.clk.Now()

	readings := []struct {
		ppm    float64
		offset time.Duration
		idem   string
	}{
		{50, 0, "tr-1"},
		{600, time.Minute, "tr-2"},     // 报警
		{700, 2 * time.Minute, "tr-3"}, // 报警（未冲销）
		{20, 3 * time.Minute, "tr-4"},  // 正常 → 冲销前两条
		{800, 4 * time.Minute, "tr-5"}, // 报警（未冲销，最新）
	}
	for _, r := range readings {
		_, err := monitor.IngestReading(ctx, &domain.GasReading{
			PointID: point.ID, GasPPM: r.ppm, OxygenPct: 20.9,
			MeasuredAt: base.Add(r.offset), IdemKey: r.idem,
		}, testActor)
		must(t, err)
	}
	trend, err := NewQueryService(f.env).GasTrend(ctx, point.ID, base.Add(-time.Hour), base.Add(time.Hour))
	must(t, err)
	if trend.Total != 5 || trend.AlarmCount != 3 || trend.NormalCount != 2 {
		t.Fatalf("趋势统计错误: %+v", trend)
	}
	if trend.MaxPPM != 800 {
		t.Fatalf("最大值错误: %v", trend.MaxPPM)
	}
	if trend.OpenAlarmCount != 1 {
		t.Fatalf("未冲销报警应为 1，实际 %d", trend.OpenAlarmCount)
	}
}
