package repository

import (
	"context"
	"database/sql"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/store"
)

const incidentCols = "id, project_id, monitor_point_id, segment_id, incident_type, level, status, description, occurred_at, escalated, resolved_by, resolved_at, resolution, version, created_at, updated_at"

// IncidentRepo 异常事件仓储。
type IncidentRepo struct {
	q store.Querier
}

// NewIncidentRepo 构造仓储。
func NewIncidentRepo(q store.Querier) *IncidentRepo { return &IncidentRepo{q: q} }

func scanIncident(s interface{ Scan(...interface{}) error }) (*domain.Incident, error) {
	var e domain.Incident
	var pointID, segmentID sql.NullInt64
	var occurredAt, createdAt, updatedAt string
	var resolvedAt sql.NullString
	var escalated int
	err := s.Scan(&e.ID, &e.ProjectID, &pointID, &segmentID, &e.IncidentType, &e.Level,
		&e.Status, &e.Description, &occurredAt, &escalated, &e.ResolvedBy, &resolvedAt,
		&e.Resolution, &e.Version, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	if pointID.Valid {
		e.MonitorPointID = &pointID.Int64
	}
	if segmentID.Valid {
		e.SegmentID = &segmentID.Int64
	}
	e.OccurredAt = mustParseTime(occurredAt)
	e.ResolvedAt, _ = parseTimePtr(resolvedAt)
	e.Escalated = intToBool(escalated)
	e.CreatedAt = mustParseTime(createdAt)
	e.UpdatedAt = mustParseTime(updatedAt)
	return &e, nil
}

// Create 插入异常事件。
func (r *IncidentRepo) Create(ctx context.Context, e *domain.Incident, now time.Time) error {
	e.CreatedAt, e.UpdatedAt = now, now
	e.Version = 1
	e.Status = domain.IncidentOpen
	if e.OccurredAt.IsZero() {
		e.OccurredAt = now
	}
	res, err := r.q.ExecContext(ctx,
		`INSERT INTO incident (project_id, monitor_point_id, segment_id, incident_type, level, status, description, occurred_at, escalated, version, created_at, updated_at)
		 VALUES (?,?,?,?,?,?,?,?,0,1,?,?)`,
		e.ProjectID, e.MonitorPointID, e.SegmentID, string(e.IncidentType), string(e.Level),
		string(e.Status), e.Description, formatTime(e.OccurredAt), formatTime(now), formatTime(now))
	if err != nil {
		return err
	}
	e.ID, err = res.LastInsertId()
	return err
}

// GetByID 按 id 查询。
func (r *IncidentRepo) GetByID(ctx context.Context, id int64) (*domain.Incident, error) {
	row := r.q.QueryRowContext(ctx, "SELECT "+incidentCols+" FROM incident WHERE id = ?", id)
	e, err := scanIncident(row)
	if err != nil {
		return nil, getOne("异常事件", id, func() error { return err })
	}
	return e, nil
}

// UpdateStatus 乐观锁更新状态（处置闭环）。
func (r *IncidentRepo) UpdateStatus(ctx context.Context, e *domain.Incident, to domain.IncidentStatus, now time.Time) error {
	err := execOptimistic(ctx, r.q,
		`UPDATE incident SET status=?, resolved_by=?, resolved_at=?, resolution=?, version=version+1, updated_at=?
		 WHERE id=? AND version=?`,
		string(to), e.ResolvedBy, formatTimePtr(e.ResolvedAt), e.Resolution,
		formatTime(now), e.ID, e.Version)
	if err != nil {
		return err
	}
	e.Version++
	e.Status = to
	e.UpdatedAt = now
	return nil
}

// Escalate 升级异常等级。
// 仅未闭环（open/processing）异常可升级，终态（resolved/closed）不可再被推进；
// 影响行数为 0 说明异常已进入终态（或不存在），返回乐观锁冲突以阻止推进。
func (r *IncidentRepo) Escalate(ctx context.Context, id int64, to domain.IncidentLevel, now time.Time) error {
	return execOptimistic(ctx, r.q,
		`UPDATE incident SET level=?, escalated=1, version=version+1, updated_at=?
		 WHERE id=? AND status IN (?,?)`,
		string(to), formatTime(now), id,
		string(domain.IncidentOpen), string(domain.IncidentProcessing))
}

// IncidentFilter 列表过滤。
type IncidentFilter struct {
	ProjectID    int64
	Status       string
	IncidentType string
}

// List 稳定分页。
func (r *IncidentRepo) List(ctx context.Context, f IncidentFilter, cursor int64, limit int) ([]*domain.Incident, error) {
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
	if f.IncidentType != "" {
		where = appendCond(where, "incident_type = ?")
		args = append(args, f.IncidentType)
	}
	args = append(args, cursor, limit)
	rows, err := r.q.QueryContext(ctx, listSQL("incident", incidentCols, where), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Incident
	for rows.Next() {
		e, err := scanIncident(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// HasOpenOfType 判断是否已存在同项目/同类型/同监测点的未闭环异常（防重复生成）。
func (r *IncidentRepo) HasOpenOfType(ctx context.Context, projectID int64, typ domain.IncidentType, pointID *int64) (bool, error) {
	var n int
	var err error
	if pointID == nil {
		err = r.q.QueryRowContext(ctx,
			`SELECT COUNT(1) FROM incident WHERE project_id=? AND incident_type=? AND monitor_point_id IS NULL AND status IN (?,?)`,
			projectID, string(typ), string(domain.IncidentOpen), string(domain.IncidentProcessing)).Scan(&n)
	} else {
		err = r.q.QueryRowContext(ctx,
			`SELECT COUNT(1) FROM incident WHERE project_id=? AND incident_type=? AND monitor_point_id=? AND status IN (?,?)`,
			projectID, string(typ), *pointID, string(domain.IncidentOpen), string(domain.IncidentProcessing)).Scan(&n)
	}
	return n > 0, err
}

// ListOpenByProject 查询项目未闭环异常。
func (r *IncidentRepo) ListOpenByProject(ctx context.Context, projectID int64) ([]*domain.Incident, error) {
	rows, err := r.q.QueryContext(ctx,
		"SELECT "+incidentCols+" FROM incident WHERE project_id = ? AND status IN (?,?) ORDER BY id",
		projectID, string(domain.IncidentOpen), string(domain.IncidentProcessing))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Incident
	for rows.Next() {
		e, err := scanIncident(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListEscalatable 查询超时未处理的 open 异常（升级扫描用）。
func (r *IncidentRepo) ListEscalatable(ctx context.Context, before time.Time) ([]*domain.Incident, error) {
	rows, err := r.q.QueryContext(ctx,
		"SELECT "+incidentCols+" FROM incident WHERE status = ? AND occurred_at <= ? ORDER BY id",
		string(domain.IncidentOpen), formatTime(before))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Incident
	for rows.Next() {
		e, err := scanIncident(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// DamagedSegmentIDs 查询项目已解决/关闭的管线损伤异常涉及的管段（待试压来源）。
func (r *IncidentRepo) DamagedSegmentIDs(ctx context.Context, projectID int64) ([]int64, error) {
	rows, err := r.q.QueryContext(ctx,
		`SELECT DISTINCT segment_id FROM incident
		 WHERE project_id = ? AND incident_type = ? AND segment_id IS NOT NULL
		   AND status IN (?,?) ORDER BY segment_id`,
		projectID, string(domain.IncidentPipelineDamage),
		string(domain.IncidentResolved), string(domain.IncidentClosed))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// HasUnresolvedDamage 判断是否还有未闭环的管线损伤异常。
func (r *IncidentRepo) HasUnresolvedDamage(ctx context.Context, projectID int64) (bool, error) {
	var n int
	err := r.q.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM incident WHERE project_id=? AND incident_type=? AND status IN (?,?)`,
		projectID, string(domain.IncidentPipelineDamage),
		string(domain.IncidentOpen), string(domain.IncidentProcessing)).Scan(&n)
	return n > 0, err
}
