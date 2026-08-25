package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"gasguard/internal/domain"
	"gasguard/internal/repository"
)

// ProjectService 负责施工项目备案、审批冻结、阶段推进与阀门复位。
type ProjectService struct {
	env *Env
}

// NewProjectService 构造服务。
func NewProjectService(env *Env) *ProjectService { return &ProjectService{env: env} }

// Create 创建项目草稿。
func (s *ProjectService) Create(ctx context.Context, p *domain.Project, actor string) error {
	if err := p.Validate(); err != nil {
		return err
	}
	if p.RiskLevel == "" {
		p.RiskLevel = domain.RiskMedium
	}
	if !p.RiskLevel.Valid() {
		return domain.Validationf("风险等级非法")
	}
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		if err := repository.NewProjectRepo(tx).Create(ctx, p, s.env.Clock.Now()); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "project.create", "project", p.ID, map[string]string{"code": p.Code})
	})
}

// Get 查询项目详情。
func (s *ProjectService) Get(ctx context.Context, id int64) (*domain.Project, error) {
	return repository.NewProjectRepo(s.env.DB).GetByID(ctx, id)
}

// List 分页查询项目。
func (s *ProjectService) List(ctx context.Context, f repository.ProjectFilter, cursor int64, limit int) ([]*domain.Project, error) {
	return repository.NewProjectRepo(s.env.DB).List(ctx, f, cursor, limit+1)
}

// transit 为项目状态流转的公共事务骨架：校验版本与状态机、更新、写快照与审计。
func (s *ProjectService) transit(ctx context.Context, id, version int64, to domain.ProjectStatus, actor, action string, extra func(tx *sql.Tx, p *domain.Project) error) error {
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		repo := repository.NewProjectRepo(tx)
		p, err := repo.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if p.Version != version {
			return domain.ErrVersionConflict
		}
		if err := domain.EnsureTransit(p.CanTransit(to), "施工项目", p.Status, to); err != nil {
			return err
		}
		if extra != nil {
			if err := extra(tx, p); err != nil {
				return err
			}
		}
		if err := repo.UpdateStatus(ctx, id, version, to, s.env.Clock.Now()); err != nil {
			return err
		}
		p.Status = to
		p.Version++
		if err := s.env.snapshot(ctx, tx, "project", id, &id, action, p); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, action, "project", id, map[string]interface{}{"to": to})
	})
}

// File 提交备案：draft → filed。
func (s *ProjectService) File(ctx context.Context, id, version int64, actor string) error {
	return s.transit(ctx, id, version, domain.ProjectFiled, actor, "project.file", nil)
}

// ComputeImpact 计算并落库影响区段（未冻结，可重复计算）。
func (s *ProjectService) ComputeImpact(ctx context.Context, projectID int64, actor string) ([]*domain.ImpactWithSegment, error) {
	var out []*domain.ImpactWithSegment
	err := s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		p, err := repository.NewProjectRepo(tx).GetByID(ctx, projectID)
		if err != nil {
			return err
		}
		if p.ImpactFrozen {
			return domain.ErrFrozen
		}
		if p.Status != domain.ProjectDraft && p.Status != domain.ProjectFiled {
			return domain.Conflictf("仅草稿/已备案状态可计算影响范围")
		}
		segments, err := repository.NewSegmentRepo(tx).ListAll(ctx)
		if err != nil {
			return err
		}
		items := domain.ComputeImpact(p, derefSegments(segments))
		if len(items) == 0 {
			return domain.Conflictf("影响半径内没有任何在役管段，无法备案审批")
		}
		if err := repository.NewImpactRepo(tx).ReplaceForProject(ctx, projectID, items, s.env.Clock.Now()); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "project.impact.compute", "project", projectID,
			map[string]interface{}{"count": len(items)})
	})
	if err != nil {
		return nil, err
	}
	out, err = repository.NewImpactRepo(s.env.DB).ListByProject(ctx, projectID)
	return out, err
}

// Approve 审批：冻结影响管段、保护方案、风险等级与监测规则版本，
// 实例化保护措施并登记施工临期作业，全部在同一事务内完成。
func (s *ProjectService) Approve(ctx context.Context, id, version, ruleVersionID int64, risk domain.RiskLevel, actor string) error {
	if !risk.Valid() {
		return domain.Validationf("风险等级非法")
	}
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		now := s.env.Clock.Now()
		projectRepo := repository.NewProjectRepo(tx)
		p, err := projectRepo.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if p.Version != version {
			return domain.ErrVersionConflict
		}
		if err := domain.EnsureTransit(p.CanTransit(domain.ProjectApproved), "施工项目", p.Status, domain.ProjectApproved); err != nil {
			return err
		}
		// 影响区段必须已计算
		impacts, err := repository.NewImpactRepo(tx).ListByProject(ctx, id)
		if err != nil {
			return err
		}
		if len(impacts) == 0 {
			return domain.Conflictf("尚未计算影响区段，不能审批")
		}
		// 规则版本必须处于启用状态
		protectionRepo := repository.NewProtectionRepo(tx)
		rv, err := protectionRepo.GetRuleVersion(ctx, ruleVersionID)
		if err != nil {
			return err
		}
		if rv.Status != domain.RuleActive {
			return domain.Conflictf("保护规则版本未启用，不能用于审批冻结")
		}
		// 冻结影响区段与项目
		if err := repository.NewImpactRepo(tx).FreezeForProject(ctx, id); err != nil {
			return err
		}
		if err := projectRepo.Freeze(ctx, id, version, rv.PlanID, ruleVersionID, risk, now); err != nil {
			return err
		}
		// 实例化保护措施
		if err := protectionRepo.CreateMeasures(ctx, id, rv.Measures, now); err != nil {
			return err
		}
		// 登记施工临期作业
		runAt := p.StartAt.Add(-s.env.Cfg.DueSoonLead)
		payload, _ := json.Marshal(map[string]int64{"project_id": id})
		if _, err := repository.NewJobRepo(tx).Enqueue(ctx, domain.JobTypeConstructionDueSoon,
			string(payload), runAt, s.env.Cfg.JobMaxAttempts, now); err != nil {
			return err
		}
		// 快照与审计
		p.Status = domain.ProjectApproved
		p.Version++
		p.ImpactFrozen = true
		p.ProtectionPlanID = &rv.PlanID
		p.RuleVersionID = &ruleVersionID
		p.RiskLevel = risk
		if err := s.env.snapshot(ctx, tx, "project", id, &id, "project.approve", p); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "project.approve", "project", id,
			map[string]interface{}{"plan_id": rv.PlanID, "rule_version_id": ruleVersionID, "risk_level": risk, "impacts": len(impacts)})
	})
}

// Cancel 取消项目；存在未结束停气窗口时禁止。
func (s *ProjectService) Cancel(ctx context.Context, id, version int64, actor string) error {
	return s.transit(ctx, id, version, domain.ProjectCancelled, actor, "project.cancel",
		func(tx *sql.Tx, p *domain.Project) error {
			wins, err := repository.NewOutageRepo(tx).List(ctx, repository.OutageFilter{ProjectID: id}, 0, 1000)
			if err != nil {
				return err
			}
			for _, w := range wins {
				if w.Status == domain.OutageConfirmed || w.Status == domain.OutageActive {
					return domain.Conflictf("存在已确认/进行中的停气窗口，不能取消项目")
				}
			}
			return nil
		})
}

// ExcavationConfirm 开挖阶段确认（幂等键防重）。
// 重复提交同一幂等键返回首次结果 duplicated=true。
func (s *ProjectService) ExcavationConfirm(ctx context.Context, id, version int64, idemKey, actor string) (bool, error) {
	if idemKey == "" {
		return false, domain.Validationf("开挖确认必须携带幂等键 idem_key")
	}
	const scope = "project.excavation"
	idemRepo := repository.NewIdempotencyRepo(s.env.DB)
	if rec, err := idemRepo.Get(ctx, scope, idemKey); err == nil {
		var resp struct {
			ProjectID int64 `json:"project_id"`
		}
		if json.Unmarshal([]byte(rec.Response), &resp) == nil && resp.ProjectID == id {
			return true, nil
		}
		return false, domain.Conflictf("幂等键已被其他请求使用")
	}
	duplicated := false
	err := s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		projectRepo := repository.NewProjectRepo(tx)
		p, err := projectRepo.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if p.Version != version {
			return domain.ErrVersionConflict
		}
		if err := domain.EnsureTransit(p.CanTransit(domain.ProjectExcavating), "施工项目", p.Status, domain.ProjectExcavating); err != nil {
			return err
		}
		// 监测点必须全部有效且覆盖施工全过程
		points, err := repository.NewMonitorRepo(tx).ListByProject(ctx, id)
		if err != nil {
			return err
		}
		if len(points) == 0 {
			return domain.Conflictf("尚未布设监测点，不允许开挖")
		}
		for _, pt := range points {
			if pt.Status != domain.MonitorActive {
				return domain.Conflictf(fmt.Sprintf("监测点 %s 非有效状态，不允许开挖", pt.Code))
			}
			if !pt.CoversProject(p) {
				return domain.Conflictf(fmt.Sprintf("监测点 %s 生效区间未覆盖施工全过程", pt.Code))
			}
		}
		if err := projectRepo.UpdateStatus(ctx, id, version, domain.ProjectExcavating, s.env.Clock.Now()); err != nil {
			return err
		}
		resp, _ := json.Marshal(map[string]int64{"project_id": id})
		if err := repository.NewIdempotencyRepo(tx).Save(ctx, scope, idemKey, "project", id, string(resp), s.env.Clock.Now()); err != nil {
			if errors.Is(err, repository.ErrDuplicateKey) {
				duplicated = true
				return domain.Conflictf("幂等键并发冲突，请重试")
			}
			return err
		}
		p.Status = domain.ProjectExcavating
		p.Version++
		if err := s.env.snapshot(ctx, tx, "project", id, &id, "project.excavation.confirm", p); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "project.excavation.confirm", "project", id, nil)
	})
	return duplicated, err
}

// StartRepair 进入修复中：要求存在管线损伤异常。
func (s *ProjectService) StartRepair(ctx context.Context, id, version int64, actor string) error {
	return s.transit(ctx, id, version, domain.ProjectRepairing, actor, "project.repair.start",
		func(tx *sql.Tx, p *domain.Project) error {
			damaged, err := repository.NewIncidentRepo(tx).DamagedSegmentIDs(ctx, id)
			if err != nil {
				return err
			}
			open, err := repository.NewIncidentRepo(tx).HasUnresolvedDamage(ctx, id)
			if err != nil {
				return err
			}
			if len(damaged) == 0 && !open {
				return domain.Conflictf("不存在管线损伤异常，无需进入修复阶段")
			}
			return nil
		})
}

// CompleteRepair 修复完成进入试压中：要求损伤异常全部闭环。
func (s *ProjectService) CompleteRepair(ctx context.Context, id, version int64, actor string) error {
	return s.transit(ctx, id, version, domain.ProjectTesting, actor, "project.repair.complete",
		func(tx *sql.Tx, p *domain.Project) error {
			open, err := repository.NewIncidentRepo(tx).HasUnresolvedDamage(ctx, id)
			if err != nil {
				return err
			}
			if open {
				return domain.Conflictf("存在未闭环的管线损伤异常，不能进入试压")
			}
			return nil
		})
}

// ValveReset 阀门复位：受影响管段上的阀门必须全部处于 open。
func (s *ProjectService) ValveReset(ctx context.Context, id, version int64, actor string) error {
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		projectRepo := repository.NewProjectRepo(tx)
		p, err := projectRepo.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if p.Version != version {
			return domain.ErrVersionConflict
		}
		if p.Status != domain.ProjectTesting && p.Status != domain.ProjectRestoreReview {
			return domain.Conflictf("仅试压中/复气复核阶段可登记阀门复位")
		}
		segIDs, err := repository.NewImpactRepo(tx).SegmentIDsByProject(ctx, id)
		if err != nil {
			return err
		}
		valves, err := repository.NewValveRepo(tx).ListBySegments(ctx, segIDs)
		if err != nil {
			return err
		}
		var dvalves []domain.Valve
		for _, v := range valves {
			dvalves = append(dvalves, *v)
		}
		if notReset := domain.CheckValveResettable(dvalves); len(notReset) > 0 {
			return domain.Conflictf("存在未复位阀门").WithDetails(map[string]interface{}{"valves": notReset})
		}
		if err := projectRepo.MarkValveReset(ctx, id, version, actor, s.env.Clock.Now()); err != nil {
			return err
		}
		p.Version++
		if err := s.env.snapshot(ctx, tx, "project", id, &id, "project.valve.reset", p); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "project.valve.reset", "project", id,
			map[string]interface{}{"valves": len(valves)})
	})
}

// Close 关闭项目：restored → closed。
func (s *ProjectService) Close(ctx context.Context, id, version int64, actor string) error {
	return s.transit(ctx, id, version, domain.ProjectClosed, actor, "project.close", nil)
}

func derefSegments(in []*domain.Segment) []domain.Segment {
	out := make([]domain.Segment, 0, len(in))
	for _, s := range in {
		out = append(out, *s)
	}
	return out
}

func designServiceBoundary05(v bool) bool {
	switch {
	case v: return v
	default: return v
	}
}
