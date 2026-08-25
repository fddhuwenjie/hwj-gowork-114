package repository

import (
	"context"
	"database/sql"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/store"
)

const outageCols = "id, project_id, segment_id, planned_start, planned_end, actual_start, actual_end, status, approved_by, version, created_at, updated_at"

// OutageRepo 停气窗口仓储。
type OutageRepo struct {
	q store.Querier
}

// NewOutageRepo 构造仓储。
func NewOutageRepo(q store.Querier) *OutageRepo { return &OutageRepo{q: q} }

func scanOutage(s interface{ Scan(...interface{}) error }) (*domain.OutageWindow, error) {
	var e domain.OutageWindow
	var ps, pe, createdAt, updatedAt string
	var as, ae sql.NullString
	err := s.Scan(&e.ID, &e.ProjectID, &e.SegmentID, &ps, &pe, &as, &ae,
		&e.Status, &e.ApprovedBy, &e.Version, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	e.PlannedStart = mustParseTime(ps)
	e.PlannedEnd = mustParseTime(pe)
	e.ActualStart, _ = parseTimePtr(as)
	e.ActualEnd, _ = parseTimePtr(ae)
	e.CreatedAt = mustParseTime(createdAt)
	e.UpdatedAt = mustParseTime(updatedAt)
	return &e, nil
}

// Create 插入停气窗口。
func (r *OutageRepo) Create(ctx context.Context, e *domain.OutageWindow, now time.Time) error {
	e.CreatedAt, e.UpdatedAt = now, now
	e.Version = 1
	e.Status = domain.OutagePlanned
	res, err := r.q.ExecContext(ctx,
		`INSERT INTO outage_window (project_id, segment_id, planned_start, planned_end, status, version, created_at, updated_at)
		 VALUES (?,?,?,?,?,1,?,?)`,
		e.ProjectID, e.SegmentID, formatTime(e.PlannedStart), formatTime(e.PlannedEnd),
		string(e.Status), formatTime(now), formatTime(now))
	if err != nil {
		return err
	}
	e.ID, err = res.LastInsertId()
	return err
}

// GetByID 按 id 查询。
func (r *OutageRepo) GetByID(ctx context.Context, id int64) (*domain.OutageWindow, error) {
	row := r.q.QueryRowContext(ctx, "SELECT "+outageCols+" FROM outage_window WHERE id = ?", id)
	e, err := scanOutage(row)
	if err != nil {
		return nil, getOne("停气窗口", id, func() error { return err })
	}
	return e, nil
}

// UpdateStatus 乐观锁更新状态（可附带实际开始/结束时间与确认人）。
func (r *OutageRepo) UpdateStatus(ctx context.Context, e *domain.OutageWindow, to domain.OutageStatus, now time.Time) error {
	err := execOptimistic(ctx, r.q,
		`UPDATE outage_window SET status=?, actual_start=?, actual_end=?, approved_by=?, version=version+1, updated_at=?
		 WHERE id=? AND version=?`,
		string(to), formatTimePtr(e.ActualStart), formatTimePtr(e.ActualEnd), e.ApprovedBy,
		formatTime(now), e.ID, e.Version)
	if err != nil {
		return err
	}
	e.Version++
	e.Status = to
	e.UpdatedAt = now
	return nil
}

// OutageFilter 列表过滤。
type OutageFilter struct {
	ProjectID int64
	SegmentID int64
	Status    string
}

// List 稳定分页。
func (r *OutageRepo) List(ctx context.Context, f OutageFilter, cursor int64, limit int) ([]*domain.OutageWindow, error) {
	where := ""
	args := []interface{}{}
	if f.ProjectID > 0 {
		where = appendCond(where, "project_id = ?")
		args = append(args, f.ProjectID)
	}
	if f.SegmentID > 0 {
		where = appendCond(where, "segment_id = ?")
		args = append(args, f.SegmentID)
	}
	if f.Status != "" {
		where = appendCond(where, "status = ?")
		args = append(args, f.Status)
	}
	args = append(args, cursor, limit)
	rows, err := r.q.QueryContext(ctx, listSQL("outage_window", outageCols, where), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.OutageWindow
	for rows.Next() {
		e, err := scanOutage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListOverlapping 查询与给定管段集合、时间区间重叠的活动窗口（冲突检测用）。
// 活动状态：planned / confirmed / active。
func (r *OutageRepo) ListOverlapping(ctx context.Context, segmentIDs []int64, start, end time.Time, excludeID int64) ([]*domain.OutageWindow, error) {
	if len(segmentIDs) == 0 {
		return nil, nil
	}
	where := "segment_id IN (" + placeholders(len(segmentIDs)) + ") AND status IN (?,?,?) AND planned_start < ? AND planned_end > ? AND id != ?"
	args := make([]interface{}, 0, len(segmentIDs)+6)
	for _, id := range segmentIDs {
		args = append(args, id)
	}
	args = append(args,
		string(domain.OutagePlanned), string(domain.OutageConfirmed), string(domain.OutageActive),
		formatTime(end), formatTime(start), excludeID)
	rows, err := r.q.QueryContext(ctx,
		"SELECT "+outageCols+" FROM outage_window WHERE "+where+" ORDER BY id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.OutageWindow
	for rows.Next() {
		e, err := scanOutage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListDueStart 查询已到开始时间、状态为 confirmed 的窗口。
func (r *OutageRepo) ListDueStart(ctx context.Context, now time.Time) ([]*domain.OutageWindow, error) {
	rows, err := r.q.QueryContext(ctx,
		"SELECT "+outageCols+" FROM outage_window WHERE status = ? AND planned_start <= ? AND planned_end > ? ORDER BY id",
		string(domain.OutageConfirmed), formatTime(now), formatTime(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanOutageRows(rows)
}

// ListDueEnd 查询已到结束时间、仍未结束的窗口（confirmed/active）。
func (r *OutageRepo) ListDueEnd(ctx context.Context, now time.Time) ([]*domain.OutageWindow, error) {
	rows, err := r.q.QueryContext(ctx,
		"SELECT "+outageCols+" FROM outage_window WHERE status IN (?,?) AND planned_end <= ? ORDER BY id",
		string(domain.OutageConfirmed), string(domain.OutageActive), formatTime(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanOutageRows(rows)
}

func scanOutageRows(rows *sql.Rows) ([]*domain.OutageWindow, error) {
	defer rows.Close()
	var out []*domain.OutageWindow
	for rows.Next() {
		e, err := scanOutage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
