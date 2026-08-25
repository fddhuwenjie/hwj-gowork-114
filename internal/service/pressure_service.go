package service

import (
	"context"
	"database/sql"

	"gasguard/internal/domain"
	"gasguard/internal/repository"
)

// PressureService 负责修复试压登记与复核。
type PressureService struct {
	env *Env
}

// NewPressureService 构造服务。
func NewPressureService(env *Env) *PressureService { return &PressureService{env: env} }

// Create 登记试压记录：项目须处于试压中；覆盖管段必须在冻结影响范围内。
func (s *PressureService) Create(ctx context.Context, t *domain.PressureTest, actor string) error {
	if err := t.Validate(); err != nil {
		return err
	}
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		p, err := repository.NewProjectRepo(tx).GetByID(ctx, t.ProjectID)
		if err != nil {
			return err
		}
		if p.Status != domain.ProjectTesting {
			return domain.Conflictf("仅试压中状态可登记试压记录")
		}
		segIDs, err := repository.NewImpactRepo(tx).SegmentIDsByProject(ctx, t.ProjectID)
		if err != nil {
			return err
		}
		for _, id := range t.SegmentIDs {
			if !containsID(segIDs, id) {
				return domain.Conflictf("试压管段不在项目冻结影响范围内")
			}
		}
		if err := repository.NewPressureTestRepo(tx).Create(ctx, t, s.env.Clock.Now()); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "pressure.create", "pressure_test", t.ID,
			map[string]interface{}{"segments": t.SegmentIDs, "result": t.Result})
	})
}

// Get 查询试压记录。
func (s *PressureService) Get(ctx context.Context, id int64) (*domain.PressureTest, error) {
	return repository.NewPressureTestRepo(s.env.DB).GetByID(ctx, id)
}

// List 分页查询试压记录。
func (s *PressureService) List(ctx context.Context, f repository.PressureFilter, cursor int64, limit int) ([]*domain.PressureTest, error) {
	return repository.NewPressureTestRepo(s.env.DB).List(ctx, f, cursor, limit+1)
}

// Review 复核试压记录。
// 复核通过且全部待试压区段覆盖达成时，同事务将项目 testing → restore_review；
// 任一环节失败整体回滚（试压复核与恢复供气推进的原子性）。
func (s *PressureService) Review(ctx context.Context, id, version int64, pass bool, note, actor string) (bool, error) {
	projectAdvanced := false
	err := s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		now := s.env.Clock.Now()
		pressureRepo := repository.NewPressureTestRepo(tx)
		rec, err := pressureRepo.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if rec.Version != version {
			return domain.ErrVersionConflict
		}
		if rec.Status != domain.PressurePending {
			return domain.Conflictf("试压记录已复核，不能重复复核")
		}
		// 试压结果为 fail 的记录不允许复核通过
		if pass && rec.Result != "pass" {
			return domain.Conflictf("试压结果为不通过，不能复核通过")
		}
		if err := pressureRepo.Review(ctx, id, version, pass, actor, note, now); err != nil {
			return err
		}
		if err := s.env.audit(ctx, tx, actor, "pressure.review", "pressure_test", id,
			map[string]interface{}{"pass": pass}); err != nil {
			return err
		}
		if !pass {
			return nil
		}
		// 覆盖检查：待试压区段 = 损伤管段 - 已复核通过覆盖管段
		damaged, err := repository.NewIncidentRepo(tx).DamagedSegmentIDs(ctx, rec.ProjectID)
		if err != nil {
			return err
		}
		tests, err := pressureRepo.ListByProject(ctx, rec.ProjectID)
		if err != nil {
			return err
		}
		var dtests []domain.PressureTest
		for _, t := range tests {
			if t.ID == id {
				// 本记录刚复核通过，内存中同步状态
				t.Status = domain.PressurePassed
			}
			dtests = append(dtests, *t)
		}
		pending := domain.PendingPressureSegments(damaged, dtests)
		if len(pending) > 0 {
			return nil // 覆盖未达成，停留在试压中
		}
		// 覆盖达成 → 同事务推进项目状态
		projectRepo := repository.NewProjectRepo(tx)
		p, err := projectRepo.GetByID(ctx, rec.ProjectID)
		if err != nil {
			return err
		}
		if p.Status != domain.ProjectTesting {
			return nil // 项目不在试压中（例如已有其他记录推进过），不重复流转
		}
		if err := projectRepo.UpdateStatus(ctx, p.ID, p.Version, domain.ProjectRestoreReview, now); err != nil {
			return err
		}
		p.Status = domain.ProjectRestoreReview
		p.Version++
		if err := s.env.snapshot(ctx, tx, "project", p.ID, &p.ID, "project.restore_review", p); err != nil {
			return err
		}
		if err := s.env.audit(ctx, tx, actor, "project.restore_review", "project", p.ID,
			map[string]interface{}{"pressure_test_id": id}); err != nil {
			return err
		}
		projectAdvanced = true
		return nil
	})
	return projectAdvanced, err
}
