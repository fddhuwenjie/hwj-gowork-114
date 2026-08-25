// Package repository 提供各实体的 SQLite 持久化实现，仅依赖 store.Querier。
package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/store"
)

// timeFormat 为持久化时间格式：UTC + 固定 9 位小数秒，保证字典序与时间序一致
// （SQLite 以 TEXT 存储并做字符串比较）。
const timeFormat = "2006-01-02T15:04:05.000000000Z07:00"

func formatTime(t time.Time) string { return t.UTC().Format(timeFormat) }

func formatTimePtr(t *time.Time) interface{} {
	if t == nil {
		return nil
	}
	return formatTime(*t)
}

func parseTime(s string) (time.Time, error) {
	return time.Parse(timeFormat, s)
}

func parseTimePtr(ns sql.NullString) (*time.Time, error) {
	if !ns.Valid || ns.String == "" {
		return nil, nil
	}
	t, err := parseTime(ns.String)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// scanTime 实现 sql.Scanner 之外的手动解析便捷函数。
func mustParseTime(s string) time.Time {
	t, _ := parseTime(s)
	return t
}

// execOptimistic 执行带版本条件的 UPDATE/DELETE；
// 影响行数为 0 时返回乐观锁冲突错误。
func execOptimistic(ctx context.Context, q store.Querier, query string, args ...interface{}) error {
	res, err := q.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return domain.ErrVersionConflict
	}
	return nil
}

// getOne 包装 QueryRow.Scan，将 sql.ErrNoRows 映射为领域 404。
func getOne(name string, id int64, scan func() error) error {
	err := scan()
	if errors.Is(err, sql.ErrNoRows) {
		return domain.NotFoundf(name, id)
	}
	return err
}

// boolToInt 将 bool 转 SQLite 整数。
func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func intToBool(n int) bool { return n != 0 }

// listSQL 组装稳定分页查询：显式列 + WHERE 条件 + id 游标 + id 升序 + limit+1。
// where 片段形如 "status = ? AND region = ?"，可为空。
func listSQL(table, columns, where string) string {
	q := "SELECT " + columns + " FROM " + table
	if where != "" {
		q += " WHERE (" + where + ") AND id > ?"
	} else {
		q += " WHERE id > ?"
	}
	q += " ORDER BY id ASC LIMIT ?"
	return q
}
