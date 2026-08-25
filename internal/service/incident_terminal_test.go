package service

import (
	"testing"

	"gasguard/internal/domain"
)

// TestIncidentTerminalIrreversible 已解决(终态)异常不可重开：
// resolved 仅可流转到 closed，不得被再次 start 重开为 processing。
// 对应业务要求"终态不可逆转"。
func TestIncidentTerminalIrreversible(t *testing.T) {
	cases := []struct {
		name string
		from domain.IncidentStatus
		to   domain.IncidentStatus
		want bool
	}{
		{"open->processing", domain.IncidentOpen, domain.IncidentProcessing, true},
		{"open->resolved", domain.IncidentOpen, domain.IncidentResolved, true},
		{"processing->resolved", domain.IncidentProcessing, domain.IncidentResolved, true},
		{"processing->open", domain.IncidentProcessing, domain.IncidentOpen, false},
		{"resolved->closed", domain.IncidentResolved, domain.IncidentClosed, true},
		{"resolved->processing(不可逆)", domain.IncidentResolved, domain.IncidentProcessing, false},
		{"resolved->resolved(不可逆)", domain.IncidentResolved, domain.IncidentResolved, false},
		{"closed->任意均不可", domain.IncidentClosed, domain.IncidentResolved, false},
		{"closed->processing均不可", domain.IncidentClosed, domain.IncidentProcessing, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			i := &domain.Incident{Status: c.from}
			if got := i.CanTransit(c.to); got != c.want {
				t.Fatalf("CanTransit(%s->%s)=%v want %v", c.from, c.to, got, c.want)
			}
		})
	}
}

// TestResolvedIncidentCannotRestart 通过服务层验证：
// 已解决异常再次收到处置指令(start)必须被拒绝，状态与版本不变。
func TestResolvedIncidentCannotRestart(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toExcavating(t)
	incidentSvc := NewIncidentService(f.env)

	damage := &domain.Incident{
		ProjectID: f.project.ID, SegmentID: &f.segment.ID,
		IncidentType: domain.IncidentPipelineDamage, Level: domain.IncidentMajor,
		Description: "开挖碰伤",
	}
	must(t, incidentSvc.Report(ctx, damage, testActor))
	damage, _ = incidentSvc.Get(ctx, damage.ID)
	must(t, incidentSvc.Handle(ctx, damage.ID, damage.Version, "start", "", testActor))
	damage, _ = incidentSvc.Get(ctx, damage.ID)
	must(t, incidentSvc.Handle(ctx, damage.ID, damage.Version, "resolve", "已修复", testActor))
	damage, _ = incidentSvc.Get(ctx, damage.ID)
	if damage.Status != domain.IncidentResolved {
		t.Fatalf("应为 resolved: %s", damage.Status)
	}
	beforeV := damage.Version

	// 终态不可逆：再次 start 必须失败
	if err := incidentSvc.Handle(ctx, damage.ID, damage.Version, "start", "", testActor); err == nil {
		t.Fatalf("已解决异常不应允许再次 start——终态不可逆被破坏")
	}
	got, _ := incidentSvc.Get(ctx, damage.ID)
	if got.Status != domain.IncidentResolved {
		t.Fatalf("终态状态被改变: %s", got.Status)
	}
	if got.Version != beforeV {
		t.Fatalf("终态版本不应变化: %d->%d", beforeV, got.Version)
	}

	// 正向：resolved 仍可正常 close
	must(t, incidentSvc.Handle(ctx, got.ID, got.Version, "close", "", testActor))
	closed, _ := incidentSvc.Get(ctx, got.ID)
	if closed.Status != domain.IncidentClosed {
		t.Fatalf("应为 closed: %s", closed.Status)
	}
}

// TestEscalateTerminalRejected 已解决/已关闭异常不可被升级（含人工与后台路径）。
func TestEscalateTerminalRejected(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toExcavating(t)
	incidentSvc := NewIncidentService(f.env)

	damage := &domain.Incident{
		ProjectID: f.project.ID, SegmentID: &f.segment.ID,
		IncidentType: domain.IncidentPipelineDamage, Level: domain.IncidentMinor,
		Description: "开挖碰伤",
	}
	must(t, incidentSvc.Report(ctx, damage, testActor))
	damage, _ = incidentSvc.Get(ctx, damage.ID)

	// 解决 → 终态
	must(t, incidentSvc.Handle(ctx, damage.ID, damage.Version, "resolve", "已修复", testActor))
	damage, _ = incidentSvc.Get(ctx, damage.ID)

	// 已解决异常不可再升级（人工升级路径校验 !Open()）
	if err := incidentSvc.Escalate(ctx, damage.ID, damage.Version, testActor); err == nil {
		t.Fatalf("已解决异常不应允许升级")
	}
}
