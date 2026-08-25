// Package service 承载全部业务规则与流程编排，向下调用 Repository，向上服务 HTTP 层。
package service

import (
	"context"
	"database/sql"
	"log/slog"

	"gasguard/internal/audit"
	"gasguard/internal/clock"
	"gasguard/internal/config"
	"gasguard/internal/repository"
	"gasguard/internal/store"
)

// Env 为服务层共享的运行环境（可注入时钟，便于测试与重启恢复演练）。
type Env struct {
	DB    *sql.DB
	Tx    *store.Transactor
	Clock clock.Clock
	Log   *slog.Logger
	Cfg   config.Config
	Audit *audit.Recorder
}

// NewEnv 构造服务环境。
func NewEnv(db *sql.DB, clk clock.Clock, log *slog.Logger, cfg config.Config) *Env {
	return &Env{
		DB:    db,
		Tx:    store.NewTransactor(db),
		Clock: clk,
		Log:   log,
		Cfg:   cfg,
		Audit: audit.NewRecorder(clk),
	}
}

// audit 在指定 Querier（可能是事务）上追加审计。
func (e *Env) audit(ctx context.Context, q store.Querier, actor, action, entityType string, entityID int64, detail interface{}) error {
	return e.Audit.Record(ctx, q, actor, action, entityType, entityID, detail)
}

// snapshot 在指定 Querier 上写入状态快照。
func (e *Env) snapshot(ctx context.Context, q store.Querier, entityType string, entityID int64, projectID *int64, trigger string, entity interface{}) error {
	return repository.NewSnapshotRepo(q).Take(ctx, entityType, entityID, projectID, trigger, entity, e.Clock.Now())
}
