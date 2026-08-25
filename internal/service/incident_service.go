package service

import (
	"context"
	"database/sql"

	"gasguard/internal/domain"
	"gasguard/internal/repository"
)

// IncidentService 负责异常事件上报、处置与升级。
type IncidentService struct {
	env *Env
}

// NewIncidentService 构造服务。
func NewIncidentService(env *Env) *IncidentService { return &IncidentService{env: env} }

// Report 人工上报异常。
func (s *IncidentService) Report(ctx context.Context, i *domain.Incident, actor string) error {
	if err := i.Validate(); err != nil {
		return err
	}
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		p, err := repository.NewProjectRepo(tx).GetByID(ctx, i.ProjectID)
		if err != nil {
			return err
		}
		if p.Terminal() {
			return domain.Conflictf("项目已终结，不能上报异常")
		}
		if i.SegmentID != nil {
			if _, err := repository.NewSegmentRepo(tx).GetByID(ctx, *i.SegmentID); err != nil {
				return domain.Validationf("异常关联管段不存在")
			}
		}
		if err := repository.NewIncidentRepo(tx).Create(ctx, i, s.env.Clock.Now()); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "incident.report", "incident", i.ID,
			map[string]interface{}{"type": i.IncidentType, "level": i.Level})
	})
}

// Get 查询异常。
func (s *IncidentService) Get(ctx context.Context, id int64) (*domain.Incident, error) {
	return repository.NewIncidentRepo(s.env.DB).GetByID(ctx, id)
}

// List 分页查询异常。
func (s *IncidentService) List(ctx context.Context, f repository.IncidentFilter, cursor int64, limit int) ([]*domain.Incident, error) {
	return repository.NewIncidentRepo(s.env.DB).List(ctx, f, cursor, limit+1)
}

// Handle 处置异常：action 为 start/resolve/close。
func (s *IncidentService) Handle(ctx context.Context, id, version int64, action, resolution, actor string) error {
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		repo := repository.NewIncidentRepo(tx)
		i, err := repo.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if i.Version != version {
			return domain.ErrVersionConflict
		}
		var to domain.IncidentStatus
		switch action {
		case "start":
			to = domain.IncidentProcessing
		case "resolve":
			to = domain.IncidentResolved
			if resolution == "" {
				return domain.Validationf("解决异常必须填写处置说明 resolution")
			}
			i.Resolution = resolution
			i.ResolvedBy = actor
			now := s.env.Clock.Now()
			i.ResolvedAt = &now
		case "close":
			to = domain.IncidentClosed
		default:
			return domain.Validationf("未知处置动作: " + action)
		}
		if err := domain.EnsureTransit(i.CanTransit(to), "异常事件", i.Status, to); err != nil {
			return err
		}
		if err := repo.UpdateStatus(ctx, i, to, s.env.Clock.Now()); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "incident."+action, "incident", id,
			map[string]interface{}{"to": to})
	})
}

// Escalate 人工升级异常等级。
func (s *IncidentService) Escalate(ctx context.Context, id, version int64, actor string) error {
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		repo := repository.NewIncidentRepo(tx)
		i, err := repo.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if i.Version != version {
			return domain.ErrVersionConflict
		}
		if !i.Open() {
			return domain.Conflictf("仅未闭环异常可以升级")
		}
		next, ok := i.Level.Next()
		if !ok {
			return domain.Conflictf("异常已是最高等级")
		}
		if err := repo.Escalate(ctx, id, next, s.env.Clock.Now()); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "incident.escalate", "incident", id,
			map[string]interface{}{"from": i.Level, "to": next})
	})
}
