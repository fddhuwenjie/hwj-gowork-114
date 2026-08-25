package repository

import (
	"context"
	"database/sql"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/store"
)

const valveCols = "id, code, segment_id, adjacent_segment_id, name, valve_type, status, position_desc, version, created_at, updated_at"

// ValveRepo 阀门仓储。
type ValveRepo struct {
	q store.Querier
}

// NewValveRepo 构造仓储。
func NewValveRepo(q store.Querier) *ValveRepo { return &ValveRepo{q: q} }

func scanValve(s interface{ Scan(...interface{}) error }) (*domain.Valve, error) {
	var e domain.Valve
	var adj sql.NullInt64
	var createdAt, updatedAt string
	err := s.Scan(&e.ID, &e.Code, &e.SegmentID, &adj, &e.Name, &e.ValveType,
		&e.Status, &e.PositionDesc, &e.Version, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	if adj.Valid {
		e.AdjacentSegmentID = &adj.Int64
	}
	e.CreatedAt = mustParseTime(createdAt)
	e.UpdatedAt = mustParseTime(updatedAt)
	return &e, nil
}

// Create 插入阀门。
func (r *ValveRepo) Create(ctx context.Context, e *domain.Valve, now time.Time) error {
	e.CreatedAt, e.UpdatedAt = now, now
	e.Version = 1
	if e.Status == "" {
		e.Status = domain.ValveOpen
	}
	res, err := r.q.ExecContext(ctx,
		`INSERT INTO valve (code, segment_id, adjacent_segment_id, name, valve_type, status, position_desc, version, created_at, updated_at)
		 VALUES (?,?,?,?,?,?,?,1,?,?)`,
		e.Code, e.SegmentID, e.AdjacentSegmentID, e.Name, e.ValveType, e.Status, e.PositionDesc,
		formatTime(now), formatTime(now))
	if err != nil {
		return err
	}
	e.ID, err = res.LastInsertId()
	return err
}

// GetByID 按 id 查询。
func (r *ValveRepo) GetByID(ctx context.Context, id int64) (*domain.Valve, error) {
	row := r.q.QueryRowContext(ctx, "SELECT "+valveCols+" FROM valve WHERE id = ?", id)
	e, err := scanValve(row)
	if err != nil {
		return nil, getOne("阀门", id, func() error { return err })
	}
	return e, nil
}

// UpdateStatus 乐观锁更新状态。
func (r *ValveRepo) UpdateStatus(ctx context.Context, id, version int64, to domain.ValveStatus, now time.Time) error {
	return execOptimistic(ctx, r.q,
		`UPDATE valve SET status=?, version=version+1, updated_at=? WHERE id=? AND version=?`,
		string(to), formatTime(now), id, version)
}

// ValveFilter 列表过滤。
type ValveFilter struct {
	SegmentID int64
	Status    string
}

// List 稳定分页。
func (r *ValveRepo) List(ctx context.Context, f ValveFilter, cursor int64, limit int) ([]*domain.Valve, error) {
	where := ""
	args := []interface{}{}
	if f.SegmentID > 0 {
		where = appendCond(where, "segment_id = ?")
		args = append(args, f.SegmentID)
	}
	if f.Status != "" {
		where = appendCond(where, "status = ?")
		args = append(args, f.Status)
	}
	args = append(args, cursor, limit)
	rows, err := r.q.QueryContext(ctx, listSQL("valve", valveCols, where), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Valve
	for rows.Next() {
		e, err := scanValve(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListBySegments 查询属于给定管段集合的全部阀门（阀门复位校验用）。
func (r *ValveRepo) ListBySegments(ctx context.Context, segmentIDs []int64) ([]*domain.Valve, error) {
	if len(segmentIDs) == 0 {
		return nil, nil
	}
	where := "segment_id IN (" + placeholders(len(segmentIDs)) + ")"
	args := make([]interface{}, 0, len(segmentIDs))
	for _, id := range segmentIDs {
		args = append(args, id)
	}
	rows, err := r.q.QueryContext(ctx,
		"SELECT "+valveCols+" FROM valve WHERE "+where+" ORDER BY id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Valve
	for rows.Next() {
		e, err := scanValve(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// AdjacentSegmentIDs 查询与给定管段通过阀门相邻的管段集合（双向）。
func (r *ValveRepo) AdjacentSegmentIDs(ctx context.Context, segmentID int64) ([]int64, error) {
	rows, err := r.q.QueryContext(ctx,
		`SELECT segment_id, adjacent_segment_id FROM valve
		 WHERE (segment_id = ? AND adjacent_segment_id IS NOT NULL) OR adjacent_segment_id = ?`,
		segmentID, segmentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	set := map[int64]bool{}
	for rows.Next() {
		var segID int64
		var adj sql.NullInt64
		if err := rows.Scan(&segID, &adj); err != nil {
			return nil, err
		}
		if segID == segmentID && adj.Valid {
			set[adj.Int64] = true
		} else if adj.Valid && adj.Int64 == segmentID {
			set[segID] = true
		}
	}
	out := make([]int64, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	return out, rows.Err()
}

func placeholders(n int) string {
	s := ""
	for i := 0; i < n; i++ {
		if i > 0 {
			s += ","
		}
		s += "?"
	}
	return s
}
