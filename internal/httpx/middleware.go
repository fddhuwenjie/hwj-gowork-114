package httpx

import (
	"log/slog"
	"net/http"
	"time"
)

// statusWriter 记录响应状态码用于访问日志。
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

// Middleware 组装请求日志与 panic 恢复。
func Middleware(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			if rec := recover(); rec != nil {
				log.Error("http panic", "path", r.URL.Path, "panic", rec)
				Error(w, Internal("服务内部错误"))
			}
		}()
		next.ServeHTTP(sw, r)
		log.Info("http",
			"method", r.Method,
			"path", r.URL.Path,
			"status", sw.status,
			"actor", Actor(r),
			"cost_ms", time.Since(start).Milliseconds(),
		)
	})
}
