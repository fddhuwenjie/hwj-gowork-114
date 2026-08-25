package store

import (
	"context"
	"database/sql"
	"fmt"
)

// Querier 抽象 *sql.DB 与 *sql.Tx 的公共能力，Repository 层只依赖它。
type Querier interface {
	ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row
}

// Transactor 提供"在事务中执行一段逻辑"的能力，出错自动回滚。
type Transactor struct {
	db *sql.DB
}

// NewTransactor 构造事务器。
func NewTransactor(db *sql.DB) *Transactor { return &Transactor{db: db} }

// DB 返回底层连接（只读用途）。
func (t *Transactor) DB() *sql.DB { return t.db }

// Transaction 以真实 SQLite 事务执行 fn；fn 返回 error 或 panic 时回滚。
func (t *Transactor) Transaction(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := t.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: 开启事务失败: %w", err)
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
	}()
	if err := fn(tx); err != nil {
		if rbErr := tx.Rollback(); rbErr != nil {
			return fmt.Errorf("store: 回滚失败: %v (原始错误: %w)", rbErr, err)
		}
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: 提交事务失败: %w", err)
	}
	return nil
}
