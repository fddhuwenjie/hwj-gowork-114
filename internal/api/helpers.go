// Package api 提供 HTTP JSON 接口层，负责路由、参数解析与响应封装。
package api

import (
	"net/http"
	"strconv"

	"gasguard/internal/httpx"
)

// queryInt64 解析 int64 查询参数，缺失返回 0。
func queryInt64(r *http.Request, key string) (int64, error) {
	s := r.URL.Query().Get(key)
	if s == "" {
		return 0, nil
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil || v < 0 {
		return 0, httpx.BadRequest("查询参数 " + key + " 非法: " + s)
	}
	return v, nil
}

// queryTime 解析 RFC3339 查询参数。
func queryTime(r *http.Request, key string) (string, error) {
	return r.URL.Query().Get(key), nil
}

// listResponse 将 limit+1 条结果包装成稳定分页响应。
func listResponse[T any](w http.ResponseWriter, items []T, limit int, idOf func(T) int64) {
	truncated := items
	hasMore := false
	if len(items) > limit {
		truncated = items[:limit]
		hasMore = true
	}
	var next int64
	if len(truncated) > 0 {
		next = idOf(truncated[len(truncated)-1])
	}
	if truncated == nil {
		truncated = []T{}
	}
	httpx.JSON(w, http.StatusOK, map[string]interface{}{
		"items":       truncated,
		"next_cursor": next,
		"has_more":    hasMore,
	})
}

// versionBody 为带乐观锁版本号的通用请求体。
type versionBody struct {
	Version int64 `json:"version"`
}

func (b *versionBody) validate() error {
	if b.Version <= 0 {
		return httpx.BadRequest("必须携带乐观锁版本号 version")
	}
	return nil
}
