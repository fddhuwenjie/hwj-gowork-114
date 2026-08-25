package repository

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/store"
)

const briefingCols = "id, project_id, briefed_by, content, status, confirmed_by, confirm_idem_key, confirmed_at, created_at"

// BriefingRepo 现场交底仓储。
type BriefingRepo struct {
	q store.Querier
}

// NewBriefingRepo 构造仓储。
func NewBriefingRepo(q store.Querier) *BriefingRepo { return &BriefingRepo{q: q} }

func scanBriefing(s interface{ Scan(...interface{}) error }) (*domain.SiteBriefing, error) {
	var e domain.SiteBriefing
	var idemKey sql.NullString
	var confirmedAt sql.NullString
	var createdAt string
	err := s.Scan(&e.ID, &e.ProjectID, &e.BriefedBy, &e.Content, &e.Status,
		&e.ConfirmedBy, &idemKey, &confirmedAt, &createdAt)
	if err != nil {
		return nil, err
	}
	e.ConfirmIdemKey = idemKey.String
	e.ConfirmedAt, _ = parseTimePtr(confirmedAt)
	e.CreatedAt = mustParseTime(createdAt)
	return &e, nil
}

// Create 插入交底记录。
func (r *BriefingRepo) Create(ctx context.Context, e *domain.SiteBriefing, now time.Time) error {
	e.CreatedAt = now
	e.Status = domain.BriefingDrafted
	res, err := r.q.ExecContext(ctx,
		`INSERT INTO site_briefing (project_id, briefed_by, content, status, created_at) VALUES (?,?,?,?,?)`,
		e.ProjectID, e.BriefedBy, e.Content, string(e.Status), formatTime(now))
	if err != nil {
		return err
	}
	e.ID, err = res.LastInsertId()
	return err
}

// GetByID 按 id 查询。
func (r *BriefingRepo) GetByID(ctx context.Context, id int64) (*domain.SiteBriefing, error) {
	row := r.q.QueryRowContext(ctx, "SELECT "+briefingCols+" FROM site_briefing WHERE id = ?", id)
	e, err := scanBriefing(row)
	if err != nil {
		return nil, getOne("现场交底", id, func() error { return err })
	}
	return e, nil
}

// GetByIdemKey 按确认幂等键查询。
func (r *BriefingRepo) GetByIdemKey(ctx context.Context, key string) (*domain.SiteBriefing, error) {
	row := r.q.QueryRowContext(ctx, "SELECT "+briefingCols+" FROM site_briefing WHERE confirm_idem_key = ?", key)
	e, err := scanBriefing(row)
	if err != nil {
		return nil, getOne("现场交底", 0, func() error { return err })
	}
	return e, nil
}

// Confirm 幂等确认交底；幂等键冲突返回 ErrDuplicateKey。
func (r *BriefingRepo) Confirm(ctx context.Context, id int64, idemKey, actor string, now time.Time) error {
	_, err := r.q.ExecContext(ctx,
		`UPDATE site_briefing SET status=?, confirmed_by=?, confirm_idem_key=?, confirmed_at=?
		 WHERE id=? AND status=?`,
		string(domain.BriefingConfirmed), actor, idemKey, formatTime(now), id, string(domain.BriefingDrafted))
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed: site_briefing.confirm_idem_key") {
			return ErrDuplicateKey
		}
		return err
	}
	return nil
}
