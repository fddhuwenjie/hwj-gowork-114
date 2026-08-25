package repository

import (
	"context"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/store"
)

const monitorCols = "id, code, project_id, segment_id, point_type, location_desc, status, effective_from, effective_to, version, created_at, updated_at"

// MonitorRepo 监测点仓储。
type MonitorRepo struct {
	q store.Querier
}

// NewMonitorRepo 构造仓储。
func NewMonitorRepo(q store.Querier) *MonitorRepo { return &MonitorRepo{q: q} }

func scanMonitor(s interface{ Scan(...interface{}) error }) (*domain.MonitorPoint, error) {
	var e domain.MonitorPoint
	var from, to, createdAt, updatedAt string
	err := s.Scan(&e.ID, &e.Code, &e.ProjectID, &e.SegmentID, &e.PointType, &e.LocationDesc,
		&e.Status, &from, &to, &e.Version, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	e.EffectiveFrom = mustParseTime(from)
	e.EffectiveTo = mustParseTime(to)
	e.CreatedAt = mustParseTime(createdAt)
	e.UpdatedAt = mustParseTime(updatedAt)
	return &e, nil
}

// Create 插入监测点。
func (r *MonitorRepo) Create(ctx context.Context, e *domain.MonitorPoint, now time.Time) error {
	e.CreatedAt, e.UpdatedAt = now, now
	e.Version = 1
	e.Status = domain.MonitorActive
	res, err := r.q.ExecContext(ctx,
		`INSERT INTO monitor_point (code, project_id, segment_id, point_type, location_desc, status, effective_from, effective_to, version, created_at, updated_at)
		 VALUES (?,?,?,?,?,?,?,?,1,?,?)`,
		e.Code, e.ProjectID, e.SegmentID, e.PointType, e.LocationDesc, string(e.Status),
		formatTime(e.EffectiveFrom), formatTime(e.EffectiveTo), formatTime(now), formatTime(now))
	if err != nil {
		return err
	}
	e.ID, err = res.LastInsertId()
	return err
}

// GetByID 按 id 查询。
func (r *MonitorRepo) GetByID(ctx context.Context, id int64) (*domain.MonitorPoint, error) {
	row := r.q.QueryRowContext(ctx, "SELECT "+monitorCols+" FROM monitor_point WHERE id = ?", id)
	e, err := scanMonitor(row)
	if err != nil {
		return nil, getOne("监测点", id, func() error { return err })
	}
	return e, nil
}

// UpdateStatus 乐观锁更新状态（封存/解封/停用）。
func (r *MonitorRepo) UpdateStatus(ctx context.Context, id, version int64, to domain.MonitorPointStatus, now time.Time) error {
	return execOptimistic(ctx, r.q,
		`UPDATE monitor_point SET status=?, version=version+1, updated_at=? WHERE id=? AND version=?`,
		string(to), formatTime(now), id, version)
}

// MonitorFilter 列表过滤。
type MonitorFilter struct {
	ProjectID int64
	Status    string
}

// List 稳定分页。
func (r *MonitorRepo) List(ctx context.Context, f MonitorFilter, cursor int64, limit int) ([]*domain.MonitorPoint, error) {
	where := ""
	args := []interface{}{}
	if f.ProjectID > 0 {
		where = appendCond(where, "project_id = ?")
		args = append(args, f.ProjectID)
	}
	if f.Status != "" {
		where = appendCond(where, "status = ?")
		args = append(args, f.Status)
	}
	args = append(args, cursor, limit)
	rows, err := r.q.QueryContext(ctx, listSQL("monitor_point", monitorCols, where), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.MonitorPoint
	for rows.Next() {
		e, err := scanMonitor(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListByProject 查询项目全部监测点。
func (r *MonitorRepo) ListByProject(ctx context.Context, projectID int64) ([]*domain.MonitorPoint, error) {
	rows, err := r.q.QueryContext(ctx,
		"SELECT "+monitorCols+" FROM monitor_point WHERE project_id = ? ORDER BY id", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.MonitorPoint
	for rows.Next() {
		e, err := scanMonitor(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListActivePoints 查询全部 active 监测点（监测超时扫描用）。
func (r *MonitorRepo) ListActivePoints(ctx context.Context) ([]*domain.MonitorPoint, error) {
	rows, err := r.q.QueryContext(ctx,
		"SELECT "+monitorCols+" FROM monitor_point WHERE status = ? ORDER BY id", string(domain.MonitorActive))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.MonitorPoint
	for rows.Next() {
		e, err := scanMonitor(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
