// Package audit 提供审计记录的统一写入入口，可随业务事务一并提交。
package audit

import (
	"context"
	"encoding/json"

	"gasguard/internal/clock"
	"gasguard/internal/repository"
	"gasguard/internal/store"
)

// Recorder 为审计记录器，通过传入的 Querier 写入（可位于业务事务内）。
type Recorder struct {
	clk clock.Clock
}

// NewRecorder 构造记录器。
func NewRecorder(clk clock.Clock) *Recorder { return &Recorder{clk: clk} }

// Record 追加一条审计，detail 以 JSON 序列化。
func (r *Recorder) Record(ctx context.Context, q store.Querier, actor, action, entityType string, entityID int64, detail interface{}) error {
	raw := "{}"
	if detail != nil {
		b, err := json.Marshal(detail)
		if err != nil {
			return err
		}
		raw = string(b)
	}
	return repository.NewAuditRepo(q).Append(ctx, actor, action, entityType, entityID, raw, r.clk.Now())
}
