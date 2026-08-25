package httpx

import (
	"context"
	"net/http"
	"strconv"
)

type ctxKey string

const paramsKey ctxKey = "httpx.params"

func withParams(r *http.Request, params map[string]string) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), paramsKey, params))
}

// Param 读取路径参数。
func Param(r *http.Request, name string) string {
	if m, ok := r.Context().Value(paramsKey).(map[string]string); ok {
		return m[name]
	}
	return ""
}

// ParamID 读取路径参数并解析为 int64。
func ParamID(r *http.Request, name string) (int64, error) {
	s := Param(r, name)
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id <= 0 {
		return 0, BadRequest("路径参数 " + name + " 非法: " + s)
	}
	return id, nil
}

// Page 为稳定分页参数：基于 id 游标，按 id 升序。
type Page struct {
	Cursor int64 `json:"-"`
	Limit  int   `json:"-"`
}

// ListResult 为分页响应包装。
type ListResult struct {
	Items      interface{} `json:"items"`
	NextCursor int64       `json:"next_cursor"`
	HasMore    bool        `json:"has_more"`
}

// ParsePage 解析 cursor/limit 查询参数，limit 默认 20、最大 100。
func ParsePage(r *http.Request) (Page, error) {
	q := r.URL.Query()
	p := Page{Limit: 20}
	if s := q.Get("cursor"); s != "" {
		c, err := strconv.ParseInt(s, 10, 64)
		if err != nil || c < 0 {
			return p, BadRequest("cursor 非法: " + s)
		}
		p.Cursor = c
	}
	if s := q.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n <= 0 {
			return p, BadRequest("limit 非法: " + s)
		}
		if n > 100 {
			n = 100
		}
		p.Limit = n
	}
	return p, nil
}

// WrapList 将查询结果包装成分页响应。
// items 长度可能为 limit+1（用于探测 has_more），本函数负责截断。
func WrapList(items interface{}, ids []int64, limit int) ListResult {
	res := ListResult{Items: items}
	if len(ids) > limit {
		res.HasMore = true
		res.NextCursor = ids[limit-1]
	} else if len(ids) > 0 {
		res.NextCursor = ids[len(ids)-1]
	}
	return res
}
