package jobs

import (
	"testing"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/repository"
	"gasguard/internal/service"
)

// TestEscalateScanSkipsTerminalIncidents 终态不可逆：后台异常升级扫描
// 不得再次推进已解决/已关闭的终态异常。
// 复现用户场景：夜间复气窗中异常升级→解决(终态)→窗口结束→后台再次推进终态异常。
func TestEscalateScanSkipsTerminalIncidents(t *testing.T) {
	env, clk := newEnv(t)
	projectID := seedProject(t, env, domain.ProjectExcavating)
	incidentRepo := repository.NewIncidentRepo(env.DB)
	incSvc := service.NewIncidentService(env)

	// 一个 open 的 minor 异常（夜间窗口中上报）
	incident := &domain.Incident{
		ProjectID: projectID, IncidentType: domain.IncidentManual, Level: domain.IncidentMinor,
		Description: "围挡缺失",
	}
	must(t, incidentRepo.Create(ctx(), incident, clk.Now()))

	s := NewScheduler(env)
	must(t, s.Recover(ctx()))

	// 夜间窗口内：后台升级 minor→major（异常仍 open）
	clk.Advance(time.Hour + time.Minute)
	s.TickOnce(ctx())
	i, _ := incidentRepo.GetByID(ctx(), incident.ID)
	if i.Level != domain.IncidentMajor {
		t.Fatalf("应升为 major: %s", i.Level)
	}

	// 窗口内解决 → 进入终态 resolved
	must(t, incSvc.Handle(ctx(), i.ID, i.Version, "resolve", "已修复围挡", "夜班员"))
	i, _ = incidentRepo.GetByID(ctx(), i.ID)
	if i.Status != domain.IncidentResolved {
		t.Fatalf("应为 resolved: %s", i.Status)
	}
	beforeV := i.Version

	// 窗口结束后推进时钟，后台升级扫描再次运行多次
	clk.Advance(2 * time.Hour)
	s.TickOnce(ctx())
	clk.Advance(2 * time.Hour)
	s.TickOnce(ctx())

	i, _ = incidentRepo.GetByID(ctx(), i.ID)
	if i.Status != domain.IncidentResolved {
		t.Fatalf("终态状态被后台改变: %s", i.Status)
	}
	if i.Version != beforeV {
		t.Fatalf("终态异常被后台再次推进: version %d->%d", beforeV, i.Version)
	}
	if i.Level != domain.IncidentMajor {
		t.Fatalf("终态异常等级被后台改变: %s", i.Level)
	}
}

// TestEscalateRepoGuardRejectsTerminal 仓储层守护：直接对终态异常调用
// Escalate 必须返回乐观锁冲突，而非静默推进。
func TestEscalateRepoGuardRejectsTerminal(t *testing.T) {
	env, clk := newEnv(t)
	projectID := seedProject(t, env, domain.ProjectExcavating)
	incidentRepo := repository.NewIncidentRepo(env.DB)
	incSvc := service.NewIncidentService(env)

	incident := &domain.Incident{
		ProjectID: projectID, IncidentType: domain.IncidentManual, Level: domain.IncidentMinor,
		Description: "围挡缺失",
	}
	must(t, incidentRepo.Create(ctx(), incident, clk.Now()))
	must(t, incSvc.Handle(ctx(), incident.ID, incident.Version, "resolve", "已修复", "夜班员"))
	i, _ := incidentRepo.GetByID(ctx(), incident.ID)
	beforeV := i.Version

	// 终态异常直接升级：仓储守护应阻止
	err := incidentRepo.Escalate(ctx(), i.ID, domain.IncidentMajor, clk.Now())
	if err != domain.ErrVersionConflict {
		t.Fatalf("终态异常升级应返回 ErrVersionConflict，实际: %v", err)
	}
	i, _ = incidentRepo.GetByID(ctx(), i.ID)
	if i.Version != beforeV || i.Level != domain.IncidentMinor {
		t.Fatalf("终态异常不应被推进: level=%s version=%d", i.Level, i.Version)
	}
}
