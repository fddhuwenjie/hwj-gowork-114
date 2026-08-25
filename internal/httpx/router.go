package httpx

import (
	"net/http"
	"strings"
	"sync"
)

// Handler 为本框架的处理函数，返回 error 由外层统一转换为错误响应。
type Handler func(w http.ResponseWriter, r *http.Request) error

type route struct {
	method string
	parts  []string
	h      Handler
}

// Router 为轻量分段路由器，支持 "{name}" 路径参数，兼容 go1.21 的 net/http。
type Router struct {
	mu     sync.RWMutex
	routes []route
}

// NewRouter 构造路由器。
func NewRouter() *Router { return &Router{} }

// Handle 注册路由，pattern 形如 "/api/v1/segments/{id}/status"。
func (rt *Router) Handle(method, pattern string, h Handler) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	parts := splitPath(pattern)
	rt.routes = append(rt.routes, route{method: method, parts: parts, h: h})
}

// GET/POST/PUT/DELETE 为 Handle 的便捷方法。
func (rt *Router) GET(p string, h Handler)    { rt.Handle(http.MethodGet, p, h) }
func (rt *Router) POST(p string, h Handler)   { rt.Handle(http.MethodPost, p, h) }
func (rt *Router) PUT(p string, h Handler)    { rt.Handle(http.MethodPut, p, h) }
func (rt *Router) DELETE(p string, h Handler) { rt.Handle(http.MethodDelete, p, h) }

// Match 查找匹配路由并提取路径参数。
func (rt *Router) Match(method, path string) (Handler, map[string]string, bool) {
	rt.mu.RLock()
	defer rt.mu.RUnlock()
	parts := splitPath(path)
	for _, r := range rt.routes {
		if r.method != method || len(r.parts) != len(parts) {
			continue
		}
		params := map[string]string{}
		ok := true
		for i, p := range r.parts {
			if strings.HasPrefix(p, "{") && strings.HasSuffix(p, "}") {
				params[p[1:len(p)-1]] = parts[i]
				continue
			}
			if p != parts[i] {
				ok = false
				break
			}
		}
		if ok {
			return r.h, params, true
		}
	}
	return nil, nil, false
}

// ServeHTTP 实现 http.Handler。
func (rt *Router) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h, params, ok := rt.Match(r.Method, r.URL.Path)
	if !ok {
		Error(w, NotFound("接口不存在: "+r.Method+" "+r.URL.Path))
		return
	}
	if len(params) > 0 {
		r = withParams(r, params)
	}
	if err := h(w, r); err != nil {
		Error(w, err)
	}
}

func splitPath(p string) []string {
	p = strings.Trim(p, "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}
