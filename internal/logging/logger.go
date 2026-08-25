// Package logging 提供基于 log/slog 的结构化日志。
package logging

import (
	"io"
	"log/slog"
)

// New 构造输出 JSON 结构化日志的 logger。
// level 支持 debug/info/warn/error，缺省 info。
func New(w io.Writer, level string) *slog.Logger {
	var lv slog.Level
	switch level {
	case "debug":
		lv = slog.LevelDebug
	case "warn":
		lv = slog.LevelWarn
	case "error":
		lv = slog.LevelError
	default:
		lv = slog.LevelInfo
	}
	h := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: lv})
	return slog.New(h)
}
