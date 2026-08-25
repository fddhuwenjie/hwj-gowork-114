package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/store"
)

const permitCols = "id, project_id, applicant, reviewer, status, preconditions_json, review_note, reviewed_at, issued_by, issued_at, version, created_at, updated_at"

// RestorePermitRepo 恢复供气许可仓储。
type RestorePermitRepo struct {
	q store.Querier
}

// NewRestorePermitRepo 构造仓储。
func NewRestorePermitRepo(q store.Querier) *RestorePermitRepo { return &RestorePermitRepo{q: q} }

func scanPermit(s interface{ Scan(...interface{}) error }) (*domain.RestorePermit, error) {
	var e domain.RestorePermit
	var preJSON, createdAt, updatedAt string
	var reviewedAt, issuedAt sql.NullString
	err := s.Scan(&e.ID, &e.ProjectID, &e.Applicant, &e.Reviewer, &e.Status, &preJSON,
		&e.ReviewNote, &reviewedAt, &e.IssuedBy, &issuedAt, &e.Version, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	if preJSON != "" && preJSON != "[]" {
		_ = json.Unmarshal([]byte(preJSON), &e.Preconditions)
	}
	e.ReviewedAt, _ = parseTimePtr(reviewedAt)
	e.IssuedAt, _ = parseTimePtr(issuedAt)
	e.CreatedAt = mustParseTime(createdAt)
	e.UpdatedAt = mustParseTime(updatedAt)
	return &e, nil
}

// Create 插入许可申请（reviewing 状态，快照前置条件）。
func (r *RestorePermitRepo) Create(ctx context.Context, e *domain.RestorePermit, now time.Time) error {
	preJSON, err := json.Marshal(e.Preconditions)
	if err != nil {
		return err
	}
	e.CreatedAt, e.UpdatedAt = now, now
	e.Version = 1
	e.Status = domain.PermitReviewing
	res, err := r.q.ExecContext(ctx,
		`INSERT INTO restore_permit (project_id, applicant, status, preconditions_json, version, created_at, updated_at)
		 VALUES (?,?,?,?,1,?,?)`,
		e.ProjectID, e.Applicant, string(e.Status), string(preJSON), formatTime(now), formatTime(now))
	if err != nil {
		return err
	}
	e.ID, err = res.LastInsertId()
	return err
}

// GetByID 按 id 查询。
func (r *RestorePermitRepo) GetByID(ctx context.Context, id int64) (*domain.RestorePermit, error) {
	row := r.q.QueryRowContext(ctx, "SELECT "+permitCols+" FROM restore_permit WHERE id = ?", id)
	e, err := scanPermit(row)
	if err != nil {
		return nil, getOne("复气许可", id, func() error { return err })
	}
	return e, nil
}

// Review 乐观锁写入复核结论（approved/rejected）。
func (r *RestorePermitRepo) Review(ctx context.Context, id, version int64, approve bool, reviewer, note string, now time.Time) error {
	status := domain.PermitApproved
	if !approve {
		status = domain.PermitRejected
	}
	return execOptimistic(ctx, r.q,
		`UPDATE restore_permit SET status=?, reviewer=?, review_note=?, reviewed_at=?, version=version+1, updated_at=?
		 WHERE id=? AND version=? AND status=?`,
		string(status), reviewer, note, formatTime(now), formatTime(now), id, version, string(domain.PermitReviewing))
}

// Issue 乐观锁签发许可。
func (r *RestorePermitRepo) Issue(ctx context.Context, id, version int64, issuer string, now time.Time) error {
	return execOptimistic(ctx, r.q,
		`UPDATE restore_permit SET status=?, issued_by=?, issued_at=?, version=version+1, updated_at=?
		 WHERE id=? AND version=? AND status=?`,
		string(domain.PermitIssued), issuer, formatTime(now), formatTime(now), id, version, string(domain.PermitApproved))
}

// LatestIssuedAt 查询项目最近一次许可签发时间（迟到数据判定用）。
func (r *RestorePermitRepo) LatestIssuedAt(ctx context.Context, projectID int64) (*time.Time, error) {
	var s sql.NullString
	err := r.q.QueryRowContext(ctx,
		`SELECT MAX(issued_at) FROM restore_permit WHERE project_id = ? AND status = ?`,
		projectID, string(domain.PermitIssued)).Scan(&s)
	if err != nil {
		return nil, err
	}
	return parseTimePtr(s)
}

// HasOpenPermit 判断项目是否已有进行中的许可（reviewing/approved）。
func (r *RestorePermitRepo) HasOpenPermit(ctx context.Context, projectID int64) (bool, error) {
	var n int
	err := r.q.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM restore_permit WHERE project_id = ? AND status IN (?,?)`,
		projectID, string(domain.PermitReviewing), string(domain.PermitApproved)).Scan(&n)
	return n > 0, err
}
