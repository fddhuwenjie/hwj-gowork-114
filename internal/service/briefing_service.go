package service

import (
	"context"
	"database/sql"
	"errors"

	"gasguard/internal/domain"
	"gasguard/internal/repository"
)

// BriefingService 负责现场交底创建与幂等确认。
type BriefingService struct {
	env *Env
}

// NewBriefingService 构造服务。
func NewBriefingService(env *Env) *BriefingService { return &BriefingService{env: env} }

// Create 创建交底记录：项目须处于已审批（approved）状态。
func (s *BriefingService) Create(ctx context.Context, b *domain.SiteBriefing, actor string) error {
	if err := b.Validate(); err != nil {
		return err
	}
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		p, err := repository.NewProjectRepo(tx).GetByID(ctx, b.ProjectID)
		if err != nil {
			return err
		}
		if p.Status != domain.ProjectApproved {
			return domain.Conflictf("仅已审批状态的项目可以创建现场交底")
		}
		if err := repository.NewBriefingRepo(tx).Create(ctx, b, s.env.Clock.Now()); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "briefing.create", "site_briefing", b.ID, nil)
	})
}

// Get 查询交底记录。
func (s *BriefingService) Get(ctx context.Context, id int64) (*domain.SiteBriefing, error) {
	return repository.NewBriefingRepo(s.env.DB).GetByID(ctx, id)
}

// ConfirmResult 为交底确认结果。
type ConfirmResult struct {
	Briefing   *domain.SiteBriefing `json:"briefing"`
	Duplicated bool                 `json:"duplicated"`
}

// Confirm 幂等确认交底：同一幂等键重复提交返回首次结果；
// 确认成功将项目 approved → briefed（同事务）。
func (s *BriefingService) Confirm(ctx context.Context, id, projectVersion int64, idemKey, actor string) (*ConfirmResult, error) {
	if idemKey == "" {
		return nil, domain.Validationf("交底确认必须携带幂等键 idem_key")
	}
	briefingRepo := repository.NewBriefingRepo(s.env.DB)
	b, err := briefingRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	// 幂等重放：该交底已用同一键确认过
	if b.Status == domain.BriefingConfirmed && b.ConfirmIdemKey == idemKey {
		return &ConfirmResult{Briefing: b, Duplicated: true}, nil
	}
	res := &ConfirmResult{}
	err = s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		txBriefingRepo := repository.NewBriefingRepo(tx)
		b, err := txBriefingRepo.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if b.Status == domain.BriefingConfirmed {
			return domain.Conflictf("交底已确认，不能重复确认（幂等键不匹配）")
		}
		projectRepo := repository.NewProjectRepo(tx)
		p, err := projectRepo.GetByID(ctx, b.ProjectID)
		if err != nil {
			return err
		}
		if p.Version != projectVersion {
			return domain.ErrVersionConflict
		}
		if err := domain.EnsureTransit(p.CanTransit(domain.ProjectBriefed), "施工项目", p.Status, domain.ProjectBriefed); err != nil {
			return err
		}
		if err := txBriefingRepo.Confirm(ctx, id, idemKey, actor, s.env.Clock.Now()); err != nil {
			if errors.Is(err, repository.ErrDuplicateKey) {
				return domain.Conflictf("幂等键已被其他交底使用")
			}
			return err
		}
		if err := projectRepo.UpdateStatus(ctx, b.ProjectID, projectVersion, domain.ProjectBriefed, s.env.Clock.Now()); err != nil {
			return err
		}
		p.Status = domain.ProjectBriefed
		p.Version++
		if err := s.env.snapshot(ctx, tx, "project", p.ID, &p.ID, "project.briefed", p); err != nil {
			return err
		}
		if err := s.env.audit(ctx, tx, actor, "briefing.confirm", "site_briefing", id, nil); err != nil {
			return err
		}
		res.Briefing, err = txBriefingRepo.GetByID(ctx, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}
