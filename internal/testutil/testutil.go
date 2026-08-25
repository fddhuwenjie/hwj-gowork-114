// Package testutil 提供测试用的临时 SQLite 数据库与配置工具。
// 注意：本包不得依赖 service 包，以免与 service 的测试形成循环引用。
package testutil

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"gasguard/internal/clock"
	"gasguard/internal/config"
	"gasguard/internal/store"
)

// BaseTime 为测试时钟的统一起始时刻。
var BaseTime = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// TestConfig 返回适合测试的配置（阈值小、间隔短）。
func TestConfig() config.Config {
	return config.Config{
		Port:                 0,
		DBPath:               "",
		JobPollInterval:      10 * time.Millisecond,
		JobMaxAttempts:       3,
		JobRetryBackoff:      20 * time.Millisecond,
		DueSoonLead:          2 * time.Hour,
		MonitorScanInterval:  time.Minute,
		MonitorTimeout:       30 * time.Minute,
		MonitorLateAfter:     10 * time.Minute,
		EscalateScanInterval: time.Minute,
		EscalateAfter:        time.Hour,
		OutageScanInterval:   10 * time.Second,
		GasWarnPPM:           100,
		GasAlarmPPM:          500,
		ShutdownTimeout:      time.Second,
	}
}

// NewDB 创建基于真实临时 SQLite 文件的数据库与测试时钟，返回配置好的连接、路径与时钟。
func NewDB(t *testing.T) (*sql.DB, string, *clock.Fake) {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	db := OpenDBAt(t, dbPath)
	return db, dbPath, clock.NewFake(BaseTime)
}

// OpenDBAt 打开（必要时创建）指定路径的 SQLite 文件并完成迁移。
func OpenDBAt(t *testing.T, dbPath string) *sql.DB {
	t.Helper()
	db, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("打开临时数据库失败: %v", err)
	}
	if err := store.Migrate(context.Background(), db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}
