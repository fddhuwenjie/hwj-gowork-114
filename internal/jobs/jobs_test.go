package jobs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"
	"time"

	"gasguard/internal/clock"
	"gasguard/internal/domain"
	"gasguard/internal/logging"
	"gasguard/internal/repository"
	"gasguard/internal/service"
	"gasguard/internal/testutil"
)

func ctx() context.Context { return context.Background() }

// newEnv 基于真实临时 SQLite 文件装配服务环境。
func newEnv(t *testing.T) (*service.Env, *clock.Fake) {
	t.Helper()
	db, dbPath, clk := testutil.NewDB(t)
	cfg := testutil.TestConfig()
	cfg.DBPath = dbPath
	return service.NewEnv(db, clk, logging.New(io.Discard, "error"), cfg), clk
}

// newEnvAt 复用既有 DB 文件装配环境（模拟进程重启）。
func newEnvAt(t *testing.T, dbPath string, clk clock.Clock) *service.Env {
	t.Helper()
	db := testutil.OpenDBAt(t, dbPath)
	cfg := testutil.TestConfig()
	cfg.DBPath = dbPath
	return service.NewEnv(db, clk, logging.New(io.Discard, "error"), cfg)
}

// TestJobRetryAndRecovery 失败作业按退避重试，成功后置 done。
func TestJobRetryAndRecovery(t *testing.T) {
	env, clk := newEnv(t)
	s := NewScheduler(env)
	repo := repository.NewJobRepo(env.DB)

	attempts := 0
	s.Register("flaky", func(ctx context.Context, payload string) error {
		attempts++
		if attempts < 3 {
			return errors.New("模拟失败")
		}
		return nil
	})

	id, err := repo.Enqueue(ctx(), "flaky", "{}", clk.Now(), 5, clk.Now())
	must(t, err)

	// 第 1 次：失败，按 attempts*backoff 退避（20ms * 1）
	s.TickOnce(ctx())
	j, err := repo.GetByID(ctx(), id)
	must(t, err)
	if j.Status != domain.JobFailed || j.Attempts != 1 {
		t.Fatalf("首次执行后应为 failed/1: %+v", j)
	}

	// 未到退避时间，不重试
	s.TickOnce(ctx())
	j, _ = repo.GetByID(ctx(), id)
	if j.Attempts != 1 {
		t.Fatalf("未到退避时间不应重试: %+v", j)
	}

	// 推进时钟越过退避时间 → 第 2 次失败
	clk.Advance(30 * time.Millisecond)
	s.TickOnce(ctx())
	j, _ = repo.GetByID(ctx(), id)
	if j.Status != domain.JobFailed || j.Attempts != 2 {
		t.Fatalf("第二次执行后应为 failed/2: %+v", j)
	}

	// 第 3 次成功
	clk.Advance(60 * time.Millisecond)
	s.TickOnce(ctx())
	j, _ = repo.GetByID(ctx(), id)
	if j.Status != domain.JobDone || j.Attempts != 3 {
		t.Fatalf("第三次执行应成功: %+v", j)
	}
	if attempts != 3 {
		t.Fatalf("处理器应被调用 3 次: %d", attempts)
	}
}

// TestJobDeadAfterMaxAttempts 达到最大次数后置 dead，不再调度。
func TestJobDeadAfterMaxAttempts(t *testing.T) {
	env, clk := newEnv(t)
	s := NewScheduler(env)
	repo := repository.NewJobRepo(env.DB)

	s.Register("always_fail", func(ctx context.Context, payload string) error {
		return errors.New("永久失败")
	})
	id, err := repo.Enqueue(ctx(), "always_fail", "{}", clk.Now(), 2, clk.Now())
	must(t, err)

	s.TickOnce(ctx()) // 第 1 次失败
	clk.Advance(time.Second)
	s.TickOnce(ctx()) // 第 2 次失败 → dead
	j, err := repo.GetByID(ctx(), id)
	must(t, err)
	if j.Status != domain.JobDead {
		t.Fatalf("达到最大次数应为 dead: %+v", j)
	}
	// dead 后不再被调度
	clk.Advance(time.Hour)
	s.TickOnce(ctx())
	j, _ = repo.GetByID(ctx(), id)
	if j.Attempts != 2 {
		t.Fatalf("dead 作业不应再执行: %+v", j)
	}
}

// TestRestartRecovery 重启恢复：遗留 running 重置、到期作业继续执行、扫描作业播种。
func TestRestartRecovery(t *testing.T) {
	env1, clk := newEnv(t)
	dbPath := env1.Cfg.DBPath
	repo1 := repository.NewJobRepo(env1.DB)

	// 进程1：登记一个到期作业，并伪造一个遗留 running 作业（崩溃现场）
	dueID, err := repo1.Enqueue(ctx(), domain.JobTypeConstructionDueSoon, `{"project_id": 1}`, clk.Now(), 3, clk.Now())
	must(t, err)
	runningID, err := repo1.Enqueue(ctx(), "flaky2", "{}", clk.Now(), 3, clk.Now())
	must(t, err)
	claimed, err := repo1.ClaimDue(ctx(), clk.Now(), 10)
	must(t, err)
	if len(claimed) != 2 {
		t.Fatalf("应认领 2 个作业: %d", len(claimed))
	}
	// 直接关闭 db（不经过 scheduler.Stop，模拟崩溃）
	_ = env1.DB.Close()

	// 进程2：重新打开同一文件，恢复 + 调度
	env2 := newEnvAt(t, dbPath, clk)
	s2 := NewScheduler(env2)
	executed := map[int64]bool{}
	s2.Register(domain.JobTypeConstructionDueSoon, func(ctx context.Context, payload string) error {
		return errors.New("项目不存在也应失败重试而非丢失")
	})
	s2.Register("flaky2", func(ctx context.Context, payload string) error {
		return nil
	})
	must(t, s2.Recover(ctx()))

	// running 已被重置为 pending
	j, err := repository.NewJobRepo(env2.DB).GetByID(ctx(), runningID)
	must(t, err)
	if j.Status != domain.JobPending {
		t.Fatalf("遗留 running 应重置为 pending: %+v", j)
	}
	// 扫描类作业已播种
	for _, typ := range []string{domain.JobTypeMonitorTimeoutScan, domain.JobTypeIncidentEscalate, domain.JobTypeOutageWindowScan} {
		exists, err := repository.NewJobRepo(env2.DB).HasPendingOfType(ctx(), typ)
		must(t, err)
		if !exists {
			t.Fatalf("重启后应播种扫描作业: %s", typ)
		}
	}

	// 调度执行：flaky2 成功（证明遗留作业可恢复执行）
	s2.TickOnce(ctx())
	j, _ = repository.NewJobRepo(env2.DB).GetByID(ctx(), runningID)
	if j.Status != domain.JobDone {
		t.Fatalf("遗留作业应恢复执行完成: %+v", j)
	}
	_ = executed
	_ = dueID
}

// TestDueSoonJob 施工临期作业：到点标记提醒并写审计。
func TestDueSoonJob(t *testing.T) {
	env, clk := newEnv(t)
	projectID := seedProject(t, env, domain.ProjectApproved)
	s := NewScheduler(env)
	repo := repository.NewJobRepo(env.DB)

	payload := fmt.Sprintf(`{"project_id": %d}`, projectID)
	_, err := repo.Enqueue(ctx(), domain.JobTypeConstructionDueSoon, payload,
		clk.Now().Add(-time.Minute), 3, clk.Now())
	must(t, err)

	s.TickOnce(ctx())
	p, err := repository.NewProjectRepo(env.DB).GetByID(ctx(), projectID)
	must(t, err)
	if !p.DueNotified {
		t.Fatalf("临期作业应标记提醒")
	}
	audits, err := repository.NewAuditRepo(env.DB).List(ctx(), repository.AuditFilter{
		EntityType: "project", EntityID: projectID,
	}, 0, 10)
	must(t, err)
	found := false
	for _, a := range audits {
		if a.Action == "project.due_soon" {
			found = true
		}
	}
	if !found {
		t.Fatalf("临期作业应写审计")
	}
}

// TestMonitorTimeoutJob 监测超时扫描：超时未上报生成异常，且可自愈重扫不重复生成。
func TestMonitorTimeoutJob(t *testing.T) {
	env, clk := newEnv(t)
	projectID := seedProject(t, env, domain.ProjectExcavating)
	seedMonitorPoint(t, env, projectID)
	s := NewScheduler(env)
	must(t, s.Recover(ctx()))

	// 未超时：无异常
	s.TickOnce(ctx())
	assertIncidentCount(t, env, projectID, domain.IncidentMonitorTimeout, 0)

	// 超时：生成异常
	clk.Advance(31 * time.Minute)
	s.TickOnce(ctx())
	assertIncidentCount(t, env, projectID, domain.IncidentMonitorTimeout, 1)

	// 再扫不重复生成（同时验证扫描作业自我重排后仍可执行）
	clk.Advance(2 * time.Minute)
	s.TickOnce(ctx())
	clk.Advance(2 * time.Minute)
	s.TickOnce(ctx())
	assertIncidentCount(t, env, projectID, domain.IncidentMonitorTimeout, 1)
}

// TestEscalateJob 异常升级扫描：超时 open 异常自动升级。
func TestEscalateJob(t *testing.T) {
	env, clk := newEnv(t)
	projectID := seedProject(t, env, domain.ProjectExcavating)
	incidentRepo := repository.NewIncidentRepo(env.DB)
	incident := &domain.Incident{
		ProjectID: projectID, IncidentType: domain.IncidentManual, Level: domain.IncidentMinor,
		Description: "围挡缺失",
	}
	must(t, incidentRepo.Create(ctx(), incident, clk.Now()))

	s := NewScheduler(env)
	must(t, s.Recover(ctx()))

	// 未超时：不升级
	s.TickOnce(ctx())
	i, _ := incidentRepo.GetByID(ctx(), incident.ID)
	if i.Level != domain.IncidentMinor {
		t.Fatalf("未超时不应升级: %s", i.Level)
	}

	// 超过升级阈值：minor → major
	clk.Advance(time.Hour + time.Minute)
	s.TickOnce(ctx())
	i, _ = incidentRepo.GetByID(ctx(), incident.ID)
	if i.Level != domain.IncidentMajor || !i.Escalated {
		t.Fatalf("超时应升级: %+v", i)
	}
}

// TestOutageWindowJob 停气窗口扫描：到点开工与结束。
func TestOutageWindowJob(t *testing.T) {
	env, clk := newEnv(t)
	projectID := seedProject(t, env, domain.ProjectApproved)
	outageRepo := repository.NewOutageRepo(env.DB)
	win := &domain.OutageWindow{
		ProjectID: projectID, SegmentID: seedSegment(t, env, "SEG-JOB"),
		PlannedStart: clk.Now().Add(time.Hour),
		PlannedEnd:   clk.Now().Add(2 * time.Hour),
	}
	must(t, outageRepo.Create(ctx(), win, clk.Now()))
	must(t, outageRepo.UpdateStatus(ctx(), win, domain.OutageConfirmed, clk.Now()))

	s := NewScheduler(env)
	must(t, s.Recover(ctx()))

	// 到开工点 → active
	clk.Advance(time.Hour + time.Second)
	s.TickOnce(ctx())
	w, _ := outageRepo.GetByID(ctx(), win.ID)
	if w.Status != domain.OutageActive {
		t.Fatalf("到开工点应为 active: %s", w.Status)
	}

	// 到结束点 → ended
	clk.Advance(time.Hour + time.Second)
	s.TickOnce(ctx())
	w, _ = outageRepo.GetByID(ctx(), win.ID)
	if w.Status != domain.OutageEnded {
		t.Fatalf("到结束点应为 ended: %s", w.Status)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("操作失败: %v", err)
	}
}

func assertIncidentCount(t *testing.T, env *service.Env, projectID int64, typ domain.IncidentType, want int) {
	t.Helper()
	items, err := repository.NewIncidentRepo(env.DB).List(ctx(), repository.IncidentFilter{
		ProjectID: projectID, IncidentType: string(typ),
	}, 0, 100)
	must(t, err)
	if len(items) != want {
		t.Fatalf("异常 %s 数量应为 %d，实际 %d", typ, want, len(items))
	}
}

// seedSegment 快速建档管段。
func seedSegment(t *testing.T, env *service.Env, code string) int64 {
	t.Helper()
	repo := repository.NewSegmentRepo(env.DB)
	seg := &domain.Segment{
		Code: code, Name: "作业测试段", Material: "steel", DiameterMM: 200, PressureLevel: "medium",
		StartLng: 121.0, StartLat: 31.0, EndLng: 121.001, EndLat: 31.001,
	}
	must(t, repo.Create(ctx(), seg, testutil.BaseTime))
	return seg.ID
}

// seedProject 快速建立指定状态的施工项目。
func seedProject(t *testing.T, env *service.Env, status domain.ProjectStatus) int64 {
	t.Helper()
	repo := repository.NewProjectRepo(env.DB)
	p := &domain.Project{
		Code: "PRJ-JOB-" + string(status), Name: "作业测试项目", Contractor: "测试方",
		Lng: 121.0, Lat: 31.0, RadiusM: 100, RiskLevel: domain.RiskMedium,
		StartAt: testutil.BaseTime.Add(time.Hour), EndAt: testutil.BaseTime.Add(48 * time.Hour),
	}
	must(t, repo.Create(ctx(), p, testutil.BaseTime))
	if status != domain.ProjectDraft {
		_, err := env.DB.ExecContext(ctx(),
			`UPDATE construction_project SET status = ? WHERE id = ?`, string(status), p.ID)
		must(t, err)
	}
	return p.ID
}

// seedMonitorPoint 快速建立覆盖施工全过程的监测点。
func seedMonitorPoint(t *testing.T, env *service.Env, projectID int64) int64 {
	t.Helper()
	repo := repository.NewMonitorRepo(env.DB)
	pt := &domain.MonitorPoint{
		Code: "MP-JOB", ProjectID: projectID, SegmentID: seedSegment(t, env, "SEG-JOB-MP"),
		PointType:     "gas",
		EffectiveFrom: testutil.BaseTime,
		EffectiveTo:   testutil.BaseTime.Add(72 * time.Hour),
	}
	must(t, repo.Create(ctx(), pt, testutil.BaseTime))
	return pt.ID
}
