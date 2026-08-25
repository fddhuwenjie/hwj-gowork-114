package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/store"
)

const pressureCols = "id, project_id, segment_ids_json, test_pressure_mpa, duration_min, medium, result, tested_by, tested_at, status, reviewed_by, reviewed_at, review_note, version, created_at, updated_at"

// PressureTestRepo 试压记录仓储。
type PressureTestRepo struct {
	q store.Querier
}

// NewPressureTestRepo 构造仓储。
func NewPressureTestRepo(q store.Querier) *PressureTestRepo { return &PressureTestRepo{q: q} }

func scanPressure(s interface{ Scan(...interface{}) error }) (*domain.PressureTest, error) {
	var e domain.PressureTest
	var segJSON, testedAt, createdAt, updatedAt string
	var reviewedAt sql.NullString
	err := s.Scan(&e.ID, &e.ProjectID, &segJSON, &e.TestPressureMPa, &e.DurationMin,
		&e.Medium, &e.Result, &e.TestedBy, &testedAt, &e.Status, &e.ReviewedBy,
		&reviewedAt, &e.ReviewNote, &e.Version, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(segJSON), &e.SegmentIDs); err != nil {
		return nil, err
	}
	e.TestedAt = mustParseTime(testedAt)
	e.ReviewedAt, _ = parseTimePtr(reviewedAt)
	e.CreatedAt = mustParseTime(createdAt)
	e.UpdatedAt = mustParseTime(updatedAt)
	return &e, nil
}

// Create 插入试压记录（pending 待复核）。
func (r *PressureTestRepo) Create(ctx context.Context, e *domain.PressureTest, now time.Time) error {
	segJSON, err := json.Marshal(e.SegmentIDs)
	if err != nil {
		return err
	}
	e.CreatedAt, e.UpdatedAt = now, now
	e.Version = 1
	e.Status = domain.PressurePending
	res, err := r.q.ExecContext(ctx,
		`INSERT INTO pressure_test (project_id, segment_ids_json, test_pressure_mpa, duration_min, medium, result, tested_by, tested_at, status, version, created_at, updated_at)
		 VALUES (?,?,?,?,?,?,?,?,?,1,?,?)`,
		e.ProjectID, string(segJSON), e.TestPressureMPa, e.DurationMin, e.Medium,
		e.Result, e.TestedBy, formatTime(e.TestedAt), string(e.Status), formatTime(now), formatTime(now))
	if err != nil {
		return err
	}
	e.ID, err = res.LastInsertId()
	return err
}

// GetByID 按 id 查询。
func (r *PressureTestRepo) GetByID(ctx context.Context, id int64) (*domain.PressureTest, error) {
	row := r.q.QueryRowContext(ctx, "SELECT "+pressureCols+" FROM pressure_test WHERE id = ?", id)
	e, err := scanPressure(row)
	if err != nil {
		return nil, getOne("试压记录", id, func() error { return err })
	}
	return e, nil
}

// Review 乐观锁写入复核结论。
func (r *PressureTestRepo) Review(ctx context.Context, id, version int64, pass bool, reviewer, note string, now time.Time) error {
	status := domain.PressurePassed
	if !pass {
		status = domain.PressureFailed
	}
	return execOptimistic(ctx, r.q,
		`UPDATE pressure_test SET status=?, reviewed_by=?, reviewed_at=?, review_note=?, version=version+1, updated_at=?
		 WHERE id=? AND version=? AND status=?`,
		string(status), reviewer, formatTime(now), note, formatTime(now), id, version, string(domain.PressurePending))
}

// PressureFilter 列表过滤。
type PressureFilter struct {
	ProjectID int64
}

// List 稳定分页。
func (r *PressureTestRepo) List(ctx context.Context, f PressureFilter, cursor int64, limit int) ([]*domain.PressureTest, error) {
	where := ""
	args := []interface{}{}
	if f.ProjectID > 0 {
		where = appendCond(where, "project_id = ?")
		args = append(args, f.ProjectID)
	}
	args = append(args, cursor, limit)
	rows, err := r.q.QueryContext(ctx, listSQL("pressure_test", pressureCols, where), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.PressureTest
	for rows.Next() {
		e, err := scanPressure(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListByProject 查询项目全部试压记录。
func (r *PressureTestRepo) ListByProject(ctx context.Context, projectID int64) ([]*domain.PressureTest, error) {
	rows, err := r.q.QueryContext(ctx,
		"SELECT "+pressureCols+" FROM pressure_test WHERE project_id = ? ORDER BY id", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.PressureTest
	for rows.Next() {
		e, err := scanPressure(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
