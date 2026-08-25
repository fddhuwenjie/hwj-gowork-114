package repository

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/store"
)

// IdempotencyRepo 幂等键仓储（scope 级通用幂等，如开挖确认）。
type IdempotencyRepo struct {
	q store.Querier
}

// NewIdempotencyRepo 构造仓储。
func NewIdempotencyRepo(q store.Querier) *IdempotencyRepo { return &IdempotencyRepo{q: q} }

// Get 查询幂等记录。
func (r *IdempotencyRepo) Get(ctx context.Context, scope, key string) (*domain.IdempotencyRecord, error) {
	row := r.q.QueryRowContext(ctx,
		`SELECT id, scope, idem_key, entity_type, entity_id, response_json, created_at FROM idempotency_key WHERE scope = ? AND idem_key = ?`,
		scope, key)
	var e domain.IdempotencyRecord
	var createdAt string
	err := row.Scan(&e.ID, &e.Scope, &e.IdemKey, &e.EntityType, &e.EntityID, &e.Response, &createdAt)
	if err != nil {
		return nil, getOne("幂等记录", 0, func() error { return err })
	}
	e.CreatedAt = mustParseTime(createdAt)
	return &e, nil
}

// Save 保存幂等记录；唯一冲突返回 ErrDuplicateKey。
func (r *IdempotencyRepo) Save(ctx context.Context, scope, key, entityType string, entityID int64, response string, now time.Time) error {
	_, err := r.q.ExecContext(ctx,
		`INSERT INTO idempotency_key (scope, idem_key, entity_type, entity_id, response_json, created_at) VALUES (?,?,?,?,?,?)`,
		scope, key, entityType, entityID, response, formatTime(now))
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return ErrDuplicateKey
		}
		return err
	}
	return nil
}

// Exists 判断幂等键是否存在。
func (r *IdempotencyRepo) Exists(ctx context.Context, scope, key string) (bool, error) {
	var n int
	err := r.q.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM idempotency_key WHERE scope = ? AND idem_key = ?`, scope, key).Scan(&n)
	if err != nil && err != sql.ErrNoRows {
		return false, err
	}
	return n > 0, nil
}
