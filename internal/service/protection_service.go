package service

import (
	"context"
	"database/sql"

	"gasguard/internal/domain"
	"gasguard/internal/repository"
)

// ProtectionService 负责保护方案、规则版本启用与项目保护措施闭环。
type ProtectionService struct {
	env *Env
}

// NewProtectionService 构造服务。
func NewProtectionService(env *Env) *ProtectionService { return &ProtectionService{env: env} }

// CreatePlan 新建保护方案。
func (s *ProtectionService) CreatePlan(ctx context.Context, p *domain.ProtectionPlan, actor string) error {
	if err := p.Validate(); err != nil {
		return err
	}
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		if err := repository.NewProtectionRepo(tx).CreatePlan(ctx, p, s.env.Clock.Now()); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "plan.create", "protection_plan", p.ID, map[string]string{"code": p.Code})
	})
}

// GetPlan 查询方案。
func (s *ProtectionService) GetPlan(ctx context.Context, id int64) (*domain.ProtectionPlan, error) {
	return repository.NewProtectionRepo(s.env.DB).GetPlan(ctx, id)
}

// ListPlans 分页查询方案。
func (s *ProtectionService) ListPlans(ctx context.Context, cursor int64, limit int) ([]*domain.ProtectionPlan, error) {
	return repository.NewProtectionRepo(s.env.DB).ListPlans(ctx, cursor, limit+1)
}

// CreateRuleVersion 为方案创建规则版本。
func (s *ProtectionService) CreateRuleVersion(ctx context.Context, planID int64, measures []string, actor string) (*domain.RuleVersion, error) {
	rv := &domain.RuleVersion{PlanID: planID, Measures: measures}
	if err := rv.Validate(); err != nil {
		return nil, err
	}
	err := s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		repo := repository.NewProtectionRepo(tx)
		if _, err := repo.GetPlan(ctx, planID); err != nil {
			return err
		}
		if err := repo.CreateRuleVersion(ctx, rv, s.env.Clock.Now()); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "plan.version.create", "protection_plan", planID,
			map[string]interface{}{"version_no": rv.VersionNo, "measures": len(measures)})
	})
	if err != nil {
		return nil, err
	}
	return rv, nil
}

// ListRuleVersions 查询方案全部版本。
func (s *ProtectionService) ListRuleVersions(ctx context.Context, planID int64) ([]*domain.RuleVersion, error) {
	return repository.NewProtectionRepo(s.env.DB).ListRuleVersions(ctx, planID)
}

// ActivateRuleVersion 启用规则版本：同事务退役旧版本并将方案置为 active。
func (s *ProtectionService) ActivateRuleVersion(ctx context.Context, id int64, actor string) error {
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		repo := repository.NewProtectionRepo(tx)
		rv, err := repo.GetRuleVersion(ctx, id)
		if err != nil {
			return err
		}
		if rv.Status == domain.RuleRetired {
			return domain.Conflictf("已退役的规则版本不能再次启用")
		}
		if err := repo.ActivateRuleVersion(ctx, id, rv.PlanID, s.env.Clock.Now()); err != nil {
			return err
		}
		if err := repo.SetPlanStatus(ctx, rv.PlanID, domain.PlanActive, s.env.Clock.Now()); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "plan.version.activate", "protection_plan", rv.PlanID,
			map[string]interface{}{"rule_version_id": id})
	})
}

// ListMeasures 查询项目保护措施项。
func (s *ProtectionService) ListMeasures(ctx context.Context, projectID int64) ([]*domain.ProjectMeasure, error) {
	return repository.NewProtectionRepo(s.env.DB).ListMeasures(ctx, projectID)
}

// MarkMeasureDone 标记措施完成（重复标记视为冲突）。
func (s *ProtectionService) MarkMeasureDone(ctx context.Context, projectID, measureID int64, actor string) error {
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		if _, err := repository.NewProjectRepo(tx).GetByID(ctx, projectID); err != nil {
			return err
		}
		if err := repository.NewProtectionRepo(tx).MarkMeasureDone(ctx, measureID, projectID, actor, s.env.Clock.Now()); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "project.measure.done", "project", projectID,
			map[string]interface{}{"measure_id": measureID})
	})
}
