package repository

import (
	"context"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/store"
)

const archiveCols = "id, archive_no, segment_id, survey_date, drawing_ref, depth_profile, notes, created_by, version, created_at, updated_at"

// ArchiveRepo 地下管线档案仓储。
type ArchiveRepo struct {
	q store.Querier
}

// NewArchiveRepo 构造仓储。
func NewArchiveRepo(q store.Querier) *ArchiveRepo { return &ArchiveRepo{q: q} }

func scanArchive(s interface{ Scan(...interface{}) error }) (*domain.Archive, error) {
	var e domain.Archive
	var createdAt, updatedAt string
	err := s.Scan(&e.ID, &e.ArchiveNo, &e.SegmentID, &e.SurveyDate, &e.DrawingRef,
		&e.DepthProfile, &e.Notes, &e.CreatedBy, &e.Version, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	e.CreatedAt = mustParseTime(createdAt)
	e.UpdatedAt = mustParseTime(updatedAt)
	return &e, nil
}

// Create 插入档案。
func (r *ArchiveRepo) Create(ctx context.Context, e *domain.Archive, now time.Time) error {
	e.CreatedAt, e.UpdatedAt = now, now
	e.Version = 1
	res, err := r.q.ExecContext(ctx,
		`INSERT INTO pipeline_archive (archive_no, segment_id, survey_date, drawing_ref, depth_profile, notes, created_by, version, created_at, updated_at)
		 VALUES (?,?,?,?,?,?,?,1,?,?)`,
		e.ArchiveNo, e.SegmentID, e.SurveyDate, e.DrawingRef, e.DepthProfile, e.Notes, e.CreatedBy,
		formatTime(now), formatTime(now))
	if err != nil {
		return err
	}
	e.ID, err = res.LastInsertId()
	return err
}

// GetByID 按 id 查询。
func (r *ArchiveRepo) GetByID(ctx context.Context, id int64) (*domain.Archive, error) {
	row := r.q.QueryRowContext(ctx, "SELECT "+archiveCols+" FROM pipeline_archive WHERE id = ?", id)
	e, err := scanArchive(row)
	if err != nil {
		return nil, getOne("管线档案", id, func() error { return err })
	}
	return e, nil
}

// Update 乐观锁更新。
func (r *ArchiveRepo) Update(ctx context.Context, e *domain.Archive, now time.Time) error {
	err := execOptimistic(ctx, r.q,
		`UPDATE pipeline_archive SET survey_date=?, drawing_ref=?, depth_profile=?, notes=?, created_by=?, version=version+1, updated_at=?
		 WHERE id=? AND version=?`,
		e.SurveyDate, e.DrawingRef, e.DepthProfile, e.Notes, e.CreatedBy,
		formatTime(now), e.ID, e.Version)
	if err != nil {
		return err
	}
	e.Version++
	e.UpdatedAt = now
	return nil
}

// ArchiveFilter 列表过滤。
type ArchiveFilter struct {
	SegmentID int64
}

// List 稳定分页。
func (r *ArchiveRepo) List(ctx context.Context, f ArchiveFilter, cursor int64, limit int) ([]*domain.Archive, error) {
	where := ""
	args := []interface{}{}
	if f.SegmentID > 0 {
		where = appendCond(where, "segment_id = ?")
		args = append(args, f.SegmentID)
	}
	args = append(args, cursor, limit)
	rows, err := r.q.QueryContext(ctx, listSQL("pipeline_archive", archiveCols, where), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Archive
	for rows.Next() {
		e, err := scanArchive(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
