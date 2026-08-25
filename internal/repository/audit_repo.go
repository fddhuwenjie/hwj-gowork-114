package repository

import (
	"context"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/store"
)

const auditCols = "id, actor, action, entity_type, entity_id, detail_json, created_at"

// AuditRepo 审计日志仓储。
type AuditRepo struct {
	q store.Querier
}

// NewAuditRepo 构造仓储。
func NewAuditRepo(q store.Querier) *AuditRepo { return &AuditRepo{q: q} }

// Append 追加审计记录。
func (r *AuditRepo) Append(ctx context.Context, actor, action, entityType string, entityID int64, detail string, now time.Time) error {
	if detail == "" {
		detail = "{}"
	}
	_, err := r.q.ExecContext(ctx,
		`INSERT INTO audit_log (actor, action, entity_type, entity_id, detail_json, created_at) VALUES (?,?,?,?,?,?)`,
		actor, action, entityType, entityID, detail, formatTime(now))
	return err
}

// AuditFilter 列表过滤。
type AuditFilter struct {
	EntityType string
	EntityID   int64
}

// List 稳定分页。
func (r *AuditRepo) List(ctx context.Context, f AuditFilter, cursor int64, limit int) ([]*domain.AuditEntry, error) {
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
	args = append(args, cursor, limit)
	rows, err := r.q.QueryContext(ctx, listSQL("audit_log", auditCols, where), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.AuditEntry
	for rows.Next() {
		var e domain.AuditEntry
		var createdAt string
		if err := rows.Scan(&e.ID, &e.Actor, &e.Action, &e.EntityType, &e.EntityID, &e.Detail, &createdAt); err != nil {
			return nil, err
		}
		e.CreatedAt = mustParseTime(createdAt)
		out = append(out, &e)
	}
	return out, rows.Err()
}
