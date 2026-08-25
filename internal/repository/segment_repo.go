package repository

import (
	"context"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/store"
)

const segmentCols = "id, code, name, material, diameter_mm, pressure_level, status, region, start_lng, start_lat, end_lng, end_lat, length_m, buried_depth_m, version, created_at, updated_at"

// SegmentRepo 管段仓储。
type SegmentRepo struct {
	q store.Querier
}

// NewSegmentRepo 构造仓储。
func NewSegmentRepo(q store.Querier) *SegmentRepo { return &SegmentRepo{q: q} }

func scanSegment(s interface{ Scan(...interface{}) error }) (*domain.Segment, error) {
	var e domain.Segment
	var createdAt, updatedAt string
	err := s.Scan(&e.ID, &e.Code, &e.Name, &e.Material, &e.DiameterMM, &e.PressureLevel,
		&e.Status, &e.Region, &e.StartLng, &e.StartLat, &e.EndLng, &e.EndLat,
		&e.LengthM, &e.BuriedDepthM, &e.Version, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	e.CreatedAt = mustParseTime(createdAt)
	e.UpdatedAt = mustParseTime(updatedAt)
	return &e, nil
}

// Create 插入管段并回填 id 与时间戳。
func (r *SegmentRepo) Create(ctx context.Context, e *domain.Segment, now time.Time) error {
	e.CreatedAt, e.UpdatedAt = now, now
	e.Version = 1
	if e.Status == "" {
		e.Status = domain.SegmentInService
	}
	res, err := r.q.ExecContext(ctx,
		`INSERT INTO pipe_segment (code, name, material, diameter_mm, pressure_level, status, region, start_lng, start_lat, end_lng, end_lat, length_m, buried_depth_m, version, created_at, updated_at)
		 VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,1,?,?)`,
		e.Code, e.Name, e.Material, e.DiameterMM, e.PressureLevel, e.Status, e.Region,
		e.StartLng, e.StartLat, e.EndLng, e.EndLat, e.LengthM, e.BuriedDepthM,
		formatTime(now), formatTime(now))
	if err != nil {
		return err
	}
	e.ID, err = res.LastInsertId()
	return err
}

// GetByID 按 id 查询。
func (r *SegmentRepo) GetByID(ctx context.Context, id int64) (*domain.Segment, error) {
	row := r.q.QueryRowContext(ctx, "SELECT "+segmentCols+" FROM pipe_segment WHERE id = ?", id)
	e, err := scanSegment(row)
	if err != nil {
		return nil, getOne("管段", id, func() error { return err })
	}
	return e, nil
}

// Update 乐观锁更新基础字段（不允许改 status，走 UpdateStatus）。
func (r *SegmentRepo) Update(ctx context.Context, e *domain.Segment, now time.Time) error {
	err := execOptimistic(ctx, r.q,
		`UPDATE pipe_segment SET name=?, material=?, diameter_mm=?, pressure_level=?, region=?,
		 start_lng=?, start_lat=?, end_lng=?, end_lat=?, length_m=?, buried_depth_m=?, version=version+1, updated_at=?
		 WHERE id=? AND version=?`,
		e.Name, e.Material, e.DiameterMM, e.PressureLevel, e.Region,
		e.StartLng, e.StartLat, e.EndLng, e.EndLat, e.LengthM, e.BuriedDepthM,
		formatTime(now), e.ID, e.Version)
	if err != nil {
		return err
	}
	e.Version++
	e.UpdatedAt = now
	return nil
}

// UpdateStatus 乐观锁更新状态。
func (r *SegmentRepo) UpdateStatus(ctx context.Context, id, version int64, to domain.SegmentStatus, now time.Time) error {
	return execOptimistic(ctx, r.q,
		`UPDATE pipe_segment SET status=?, version=version+1, updated_at=? WHERE id=? AND version=?`,
		string(to), formatTime(now), id, version)
}

// SegmentFilter 列表过滤。
type SegmentFilter struct {
	Status string
	Region string
}

// List 稳定分页查询，返回 limit+1 条供上层探测 has_more。
func (r *SegmentRepo) List(ctx context.Context, f SegmentFilter, cursor int64, limit int) ([]*domain.Segment, error) {
	where := ""
	args := []interface{}{}
	if f.Status != "" {
		where = appendCond(where, "status = ?")
		args = append(args, f.Status)
	}
	if f.Region != "" {
		where = appendCond(where, "region = ?")
		args = append(args, f.Region)
	}
	args = append(args, cursor, limit)
	rows, err := r.q.QueryContext(ctx, listSQL("pipe_segment", segmentCols, where), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Segment
	for rows.Next() {
		e, err := scanSegment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListAll 查询全部未退役管段（影响计算用）。
func (r *SegmentRepo) ListAll(ctx context.Context) ([]*domain.Segment, error) {
	rows, err := r.q.QueryContext(ctx,
		"SELECT "+segmentCols+" FROM pipe_segment WHERE status != ? ORDER BY id", string(domain.SegmentRetired))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Segment
	for rows.Next() {
		e, err := scanSegment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func appendCond(where, cond string) string {
	if where == "" {
		return cond
	}
	return where + " AND " + cond
}
