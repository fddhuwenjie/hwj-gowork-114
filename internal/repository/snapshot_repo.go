package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/store"
)

const snapshotCols = "id, entity_type, entity_id, project_id, trigger, snapshot_json, taken_at"

// SnapshotRepo 状态快照仓储。
type SnapshotRepo struct {
	q store.Querier
}

// NewSnapshotRepo 构造仓储。
func NewSnapshotRepo(q store.Querier) *SnapshotRepo { return &SnapshotRepo{q: q} }

// Take 以 JSON 全量方式记录实体快照。
func (r *SnapshotRepo) Take(ctx context.Context, entityType string, entityID int64, projectID *int64, trigger string, entity interface{}, now time.Time) error {
	raw, err := json.Marshal(entity)
	if err != nil {
		return err
	}
	_, err = r.q.ExecContext(ctx,
		`INSERT INTO state_snapshot (entity_type, entity_id, project_id, trigger, snapshot_json, taken_at) VALUES (?,?,?,?,?,?)`,
		entityType, entityID, projectID, trigger, string(raw), formatTime(now))
	return err
}

// SnapshotFilter 列表过滤。
type SnapshotFilter struct {
	EntityType string
	EntityID   int64
	ProjectID  int64
}

// List 稳定分页。
func (r *SnapshotRepo) List(ctx context.Context, f SnapshotFilter, cursor int64, limit int) ([]*domain.Snapshot, error) {
	where := ""
	args := []interface{}{}
	if f.EntityType != "" {
		where = appendCond(where, "entity_type = ?")
		args = append(args, f.EntityType)
	}
	if f.EntityID > 0 {
		where = appendCond(where, "entity_id = ?")
		args = append(args, f.EntityID)
	}
	if f.ProjectID > 0 {
		where = appendCond(where, "project_id = ?")
		args = append(args, f.ProjectID)
	}
	args = append(args, cursor, limit)
	rows, err := r.q.QueryContext(ctx, listSQL("state_snapshot", snapshotCols, where), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Snapshot
	for rows.Next() {
		var e domain.Snapshot
		var projectID sql.NullInt64
		var takenAt string
		if err := rows.Scan(&e.ID, &e.EntityType, &e.EntityID, &projectID, &e.Trigger, &e.Snapshot, &takenAt); err != nil {
			return nil, err
		}
		if projectID.Valid {
			e.ProjectID = &projectID.Int64
		}
		e.TakenAt = mustParseTime(takenAt)
		out = append(out, &e)
	}
	return out, rows.Err()
}
