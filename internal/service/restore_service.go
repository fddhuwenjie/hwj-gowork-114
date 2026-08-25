package service

import (
	"context"
	"database/sql"
	"fmt"

	"gasguard/internal/domain"
	"gasguard/internal/repository"
	"gasguard/internal/store"
)

// RestoreService 负责恢复供气前置条件检查、许可申请、复核与签发。
type RestoreService struct {
	env *Env
}

// NewRestoreService 构造服务。
func NewRestoreService(env *Env) *RestoreService { return &RestoreService{env: env} }

// CheckPreconditions 逐项检查复气前置条件（供申请、复核、签发与专题查询共用）。
func (s *RestoreService) CheckPreconditions(ctx context.Context, q store.Querier, projectID int64) ([]domain.PrecondItem, error) {
	projectRepo := repository.NewProjectRepo(q)
	p, err := projectRepo.GetByID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	items := []domain.PrecondItem{}

	// 1. 项目处于复气复核阶段
	items = append(items, domain.PrecondItem{
		Key: "project_status", Name: "项目处于复气复核阶段",
		Pass:   p.Status == domain.ProjectRestoreReview,
		Detail: fmt.Sprintf("当前状态: %s", p.Status),
	})

	// 2. 无未闭环异常事件
	openIncidents, err := repository.NewIncidentRepo(q).ListOpenByProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	items = append(items, domain.PrecondItem{
		Key: "no_open_incidents", Name: "无未闭环异常事件",
		Pass:   len(openIncidents) == 0,
		Detail: fmt.Sprintf("未闭环异常: %d 起", len(openIncidents)),
	})

	// 3. 待试压区段覆盖率为 100%
	damaged, err := repository.NewIncidentRepo(q).DamagedSegmentIDs(ctx, projectID)
	if err != nil {
		return nil, err
	}
	tests, err := repository.NewPressureTestRepo(q).ListByProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	var dtests []domain.PressureTest
	for _, t := range tests {
		dtests = append(dtests, *t)
	}
	pending := domain.PendingPressureSegments(damaged, dtests)
	items = append(items, domain.PrecondItem{
		Key: "pressure_coverage", Name: "受损区段试压覆盖并复核通过",
		Pass:   len(pending) == 0,
		Detail: fmt.Sprintf("受损区段 %d 个，待试压 %d 个", len(damaged), len(pending)),
	})

	// 4. 阀门已复位
	items = append(items, domain.PrecondItem{
		Key: "valve_reset", Name: "停气阀门已全部复位",
		Pass: p.ValveResetAt != nil,
		Detail: func() string {
			if p.ValveResetAt != nil {
				return "复位人: " + p.ValveResetBy
			}
			return "未登记阀门复位"
		}(),
	})

	// 5. 必需保护措施全部完成
	measures, err := repository.NewProtectionRepo(q).ListMeasures(ctx, projectID)
	if err != nil {
		return nil, err
	}
	missing := 0
	for _, m := range measures {
		if m.Required && !m.Done {
			missing++
		}
	}
	items = append(items, domain.PrecondItem{
		Key: "protection_measures", Name: "必需保护措施全部完成",
		Pass:   missing == 0,
		Detail: fmt.Sprintf("措施 %d 项，未完成 %d 项", len(measures), missing),
	})

	// 6. 无未冲销的气体报警
	readings, err := repository.NewGasReadingRepo(q).ListByProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	byPoint := map[int64][]domain.GasReading{}
	for _, r := range readings {
		byPoint[r.PointID] = append(byPoint[r.PointID], *r)
	}
	openAlarms := 0
	for pointID, rs := range byPoint {
		trend := domain.AnalyzeGasTrend(pointID, p.StartAt, s.env.Clock.Now(), rs)
		openAlarms += trend.OpenAlarmCount
	}
	items = append(items, domain.PrecondItem{
		Key: "no_open_gas_alarm", Name: "无未冲销的气体报警",
		Pass:   openAlarms == 0,
		Detail: fmt.Sprintf("未冲销报警: %d 条", openAlarms),
	})

	return items, nil
}

// AllPassed 判断前置条件是否全部通过。
func AllPassed(items []domain.PrecondItem) bool {
	for _, it := range items {
		if !it.Pass {
			return false
		}
	}
	return true
}

// Apply 申请复气许可：项目须处于复气复核阶段且无进行中许可；前置条件快照随单保存。
func (s *RestoreService) Apply(ctx context.Context, projectID int64, applicant, actor string) (*domain.RestorePermit, error) {
	permit := &domain.RestorePermit{ProjectID: projectID, Applicant: applicant}
	if err := permit.Validate(); err != nil {
		return nil, err
	}
	err := s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		p, err := repository.NewProjectRepo(tx).GetByID(ctx, projectID)
		if err != nil {
			return err
		}
		if p.Status != domain.ProjectRestoreReview {
			return domain.Conflictf("项目未处于复气复核阶段，不能申请许可")
		}
		permitRepo := repository.NewRestorePermitRepo(tx)
		open, err := permitRepo.HasOpenPermit(ctx, projectID)
		if err != nil {
			return err
		}
		if open {
			return domain.Conflictf("项目已存在进行中的复气许可")
		}
		items, err := s.CheckPreconditions(ctx, tx, projectID)
		if err != nil {
			return err
		}
		permit.Preconditions = items
		if err := permitRepo.Create(ctx, permit, s.env.Clock.Now()); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "permit.apply", "restore_permit", permit.ID,
			map[string]interface{}{"applicant": applicant})
	})
	if err != nil {
		return nil, err
	}
	return permit, nil
}

// Get 查询许可。
func (s *RestoreService) Get(ctx context.Context, id int64) (*domain.RestorePermit, error) {
	return repository.NewRestorePermitRepo(s.env.DB).GetByID(ctx, id)
}

// Review 复核许可：复核人必须不同于申请人；通过要求前置条件全部满足（实时重查）。
func (s *RestoreService) Review(ctx context.Context, id, version int64, approve bool, reviewer, note string) error {
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		permitRepo := repository.NewRestorePermitRepo(tx)
		permit, err := permitRepo.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if permit.Version != version {
			return domain.ErrVersionConflict
		}
		if permit.Status != domain.PermitReviewing {
			return domain.Conflictf("许可不在复核中状态")
		}
		if reviewer == permit.Applicant {
			return domain.ErrPermitActor
		}
		if approve {
			items, err := s.CheckPreconditions(ctx, tx, permit.ProjectID)
			if err != nil {
				return err
			}
			if !AllPassed(items) {
				return domain.PreconditionError(items)
			}
		}
		if err := permitRepo.Review(ctx, id, version, approve, reviewer, note, s.env.Clock.Now()); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, reviewer, "permit.review", "restore_permit", id,
			map[string]interface{}{"approve": approve, "note": note})
	})
}

// Issue 签发许可：复核通过 + 实时前置条件复核，同事务将项目置为已复气并写快照。
func (s *RestoreService) Issue(ctx context.Context, id, version int64, actor string) error {
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		now := s.env.Clock.Now()
		permitRepo := repository.NewRestorePermitRepo(tx)
		permit, err := permitRepo.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if permit.Version != version {
			return domain.ErrVersionConflict
		}
		if permit.Status != domain.PermitApproved {
			return domain.Conflictf("许可未复核通过，不能签发")
		}
		// 签发前实时复核前置条件（气体异常/措施缺失不得复气）
		items, err := s.CheckPreconditions(ctx, tx, permit.ProjectID)
		if err != nil {
			return err
		}
		if !AllPassed(items) {
			return domain.PreconditionError(items)
		}
		if err := permitRepo.Issue(ctx, id, version, actor, now); err != nil {
			return err
		}
		// 同事务推进项目状态
		projectRepo := repository.NewProjectRepo(tx)
		p, err := projectRepo.GetByID(ctx, permit.ProjectID)
		if err != nil {
			return err
		}
		if p.Status != domain.ProjectRestoreReview {
			return domain.Conflictf("项目状态已变化，不能签发")
		}
		if err := projectRepo.UpdateStatus(ctx, p.ID, p.Version, domain.ProjectRestored, now); err != nil {
			return err
		}
		p.Status = domain.ProjectRestored
		p.Version++
		if err := s.env.snapshot(ctx, tx, "project", p.ID, &p.ID, "project.restored", p); err != nil {
			return err
		}
		if err := s.env.snapshot(ctx, tx, "restore_permit", id, &p.ID, "permit.issued", permit); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "permit.issue", "restore_permit", id,
			map[string]interface{}{"project_id": p.ID})
	})
}
