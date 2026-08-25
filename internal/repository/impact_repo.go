package repository

import (
	"context"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/store"
)

const impactCols = "id, project_id, segment_id, distance_m, impact_level, frozen, created_at"

// ImpactRepo 影响范围仓储。
type ImpactRepo struct {
	q store.Querier
}

// NewImpactRepo 构造仓储。
func NewImpactRepo(q store.Querier) *ImpactRepo { return &ImpactRepo{q: q} }

func scanImpact(s interface{ Scan(...interface{}) error }) (*domain.ImpactScope, error) {
	var e domain.ImpactScope
	var createdAt string
	var frozen int
	err := s.Scan(&e.ID, &e.ProjectID, &e.SegmentID, &e.DistanceM, &e.ImpactLevel, &frozen, &createdAt)
	if err != nil {
		return nil, err
	}
	e.Frozen = intToBool(frozen)
	e.CreatedAt = mustParseTime(createdAt)
	return &e, nil
}

// ReplaceForProject 重新落库某项目的影响计算结果（未冻结态，先删后插）。
func (r *ImpactRepo) ReplaceForProject(ctx context.Context, projectID int64, items []domain.ImpactScope, now time.Time) error {
	if _, err := r.q.ExecContext(ctx,
		`DELETE FROM impact_scope WHERE project_id = ? AND frozen = 0`, projectID); err != nil {
		return err
	}
	for _, it := range items {
		if _, err := r.q.ExecContext(ctx,
			`INSERT INTO impact_scope (project_id, segment_id, distance_m, impact_level, frozen, created_at)
			 VALUES (?,?,?,?,0,?) ON CONFLICT(project_id, segment_id) DO UPDATE SET distance_m=excluded.distance_m, impact_level=excluded.impact_level`,
			it.ProjectID, it.SegmentID, it.DistanceM, string(it.ImpactLevel), formatTime(now)); err != nil {
			return err
		}
	}
	return nil
}

// FreezeForProject 将项目影响区段置为冻结。
func (r *ImpactRepo) FreezeForProject(ctx context.Context, projectID int64) error {
	_, err := r.q.ExecContext(ctx, `UPDATE impact_scope SET frozen = 1 WHERE project_id = ?`, projectID)
	return err
}

// ListByProject 查询项目的影响区段（含管段摘要）。
func (r *ImpactRepo) ListByProject(ctx context.Context, projectID int64) ([]*domain.ImpactWithSegment, error) {
	rows, err := r.q.QueryContext(ctx,
		`SELECT i.`+"id"+`, i.project_id, i.segment_id, i.distance_m, i.impact_level, i.frozen, i.created_at, s.code, s.name
		 FROM impact_scope i JOIN pipe_segment s ON s.id = i.segment_id
		 WHERE i.project_id = ? ORDER BY i.id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.ImpactWithSegment
	for rows.Next() {
		var e domain.ImpactWithSegment
		var createdAt string
		var frozen int
		if err := rows.Scan(&e.ID, &e.ProjectID, &e.SegmentID, &e.DistanceM, &e.ImpactLevel, &frozen, &createdAt, &e.SegmentCode, &e.SegmentName); err != nil {
			return nil, err
		}
		e.Frozen = intToBool(frozen)
		e.CreatedAt = mustParseTime(createdAt)
		out = append(out, &e)
	}
	return out, rows.Err()
}

// SegmentIDsByProject 返回项目影响管段 id 集合。
func (r *ImpactRepo) SegmentIDsByProject(ctx context.Context, projectID int64) ([]int64, error) {
	rows, err := r.q.QueryContext(ctx,
		`SELECT segment_id FROM impact_scope WHERE project_id = ? ORDER BY segment_id`, projectID)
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

// ProjectsBySegment 返回影响范围覆盖指定管段的项目 id 集合（用于影响冲突查询）。
func (r *ImpactRepo) ProjectsBySegment(ctx context.Context, segmentID int64, excludeProjectID int64) ([]int64, error) {
	rows, err := r.q.QueryContext(ctx,
		`SELECT DISTINCT project_id FROM impact_scope WHERE segment_id = ? AND project_id != ? ORDER BY project_id`,
		segmentID, excludeProjectID)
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
