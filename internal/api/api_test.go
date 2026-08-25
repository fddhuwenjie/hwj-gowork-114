package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gasguard/internal/logging"
	"gasguard/internal/service"
	"gasguard/internal/testutil"
)

// newTestServer 基于临时 SQLite 启动测试 HTTP 服务。
func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	db, dbPath, clk := testutil.NewDB(t)
	cfg := testutil.TestConfig()
	cfg.DBPath = dbPath
	env := service.NewEnv(db, clk, logging.New(io.Discard, "error"), cfg)
	s := NewServer(env)
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	return srv
}

func doJSON(t *testing.T, method, url string, body string) (int, map[string]interface{}) {
	t.Helper()
	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	} else {
		reader = strings.NewReader("{}")
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("构造请求失败: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Actor", "接口测试员")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()
	var out map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

// TestHealthz 健康检查。
func TestHealthz(t *testing.T) {
	srv := newTestServer(t)
	code, body := doJSON(t, http.MethodGet, srv.URL+"/healthz", "")
	if code != http.StatusOK || body["status"] != "ok" {
		t.Fatalf("健康检查异常: %d %v", code, body)
	}
}

// TestHTTPCreateAndPage 通过 HTTP 创建管段并验证稳定分页响应结构。
func TestHTTPCreateAndPage(t *testing.T) {
	srv := newTestServer(t)
	for i := 0; i < 3; i++ {
		code, body := doJSON(t, http.MethodPost, srv.URL+"/api/v1/segments", `{
			"code": "SEG-H`+string(rune('0'+i))+`", "name": "接口段", "material": "steel",
			"diameter_mm": 300, "pressure_level": "medium",
			"start_lng": 121.0, "start_lat": 31.0, "end_lng": 121.001, "end_lat": 31.001
		}`)
		if code != http.StatusCreated {
			t.Fatalf("创建管段失败: %d %v", code, body)
		}
	}
	code, body := doJSON(t, http.MethodGet, srv.URL+"/api/v1/segments?limit=2", "")
	if code != http.StatusOK {
		t.Fatalf("分页查询失败: %d", code)
	}
	items, ok := body["items"].([]interface{})
	if !ok || len(items) != 2 {
		t.Fatalf("分页 items 错误: %v", body)
	}
	if body["has_more"] != true {
		t.Fatalf("应有下一页: %v", body)
	}
	cursor := int64(body["next_cursor"].(float64))
	code, body2 := doJSON(t, http.MethodGet, srv.URL+"/api/v1/segments?limit=2&cursor="+itoa(cursor), "")
	if code != http.StatusOK {
		t.Fatalf("第二页查询失败: %d", code)
	}
	items2 := body2["items"].([]interface{})
	if len(items2) != 1 || body2["has_more"] != false {
		t.Fatalf("第二页内容错误: %v", body2)
	}
}

// TestHTTPErrorFormat 统一错误结构。
func TestHTTPErrorFormat(t *testing.T) {
	srv := newTestServer(t)
	// 404
	code, body := doJSON(t, http.MethodGet, srv.URL+"/api/v1/segments/999", "")
	if code != http.StatusNotFound {
		t.Fatalf("应返回 404: %d", code)
	}
	errObj, ok := body["error"].(map[string]interface{})
	if !ok || errObj["code"] != "NOT_FOUND" {
		t.Fatalf("错误结构不符: %v", body)
	}
	// 400：缺必填字段
	code, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/segments", `{"code":"X"}`)
	if code != http.StatusBadRequest {
		t.Fatalf("应返回 400: %d %v", code, body)
	}
	// 404 路由不存在
	code, _ = doJSON(t, http.MethodGet, srv.URL+"/api/v1/nope", "")
	if code != http.StatusNotFound {
		t.Fatalf("未知路由应返回 404: %d", code)
	}
}

// TestHTTPOptimisticLock 通过 HTTP 验证乐观锁冲突返回 409。
func TestHTTPOptimisticLock(t *testing.T) {
	srv := newTestServer(t)
	code, seg := doJSON(t, http.MethodPost, srv.URL+"/api/v1/segments", `{
		"code": "SEG-L", "name": "锁测试", "material": "steel",
		"diameter_mm": 300, "pressure_level": "medium",
		"start_lng": 121.0, "start_lat": 31.0, "end_lng": 121.001, "end_lat": 31.001
	}`)
	if code != http.StatusCreated {
		t.Fatalf("创建失败: %d", code)
	}
	id := int64(seg["id"].(float64))
	code, _ = doJSON(t, http.MethodPost, srv.URL+"/api/v1/segments/"+itoa(id)+"/status",
		`{"version": 99, "status": "suspended"}`)
	if code != http.StatusConflict {
		t.Fatalf("版本冲突应返回 409: %d", code)
	}
	code, _ = doJSON(t, http.MethodPost, srv.URL+"/api/v1/segments/"+itoa(id)+"/status",
		`{"version": 1, "status": "suspended"}`)
	if code != http.StatusOK {
		t.Fatalf("正确版本应成功: %d", code)
	}
}

// TestUIPages Web 页面可访问。
func TestUIPages(t *testing.T) {
	srv := newTestServer(t)
	for path, want := range map[string]string{
		"/":               "城市燃气管网",
		"/static/app.js":  "施工审批",
		"/static/app.css": "panel",
	} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatalf("页面请求失败: %v", err)
		}
		body := make([]byte, 4096)
		n, _ := resp.Body.Read(body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s 应返回 200: %d", path, resp.StatusCode)
		}
		if !strings.Contains(string(body[:n]), want) {
			t.Fatalf("%s 内容不含 %q", path, want)
		}
	}
}

// TestProjectNotFound 项目不存在返回 404。
func TestProjectNotFound(t *testing.T) {
	srv := newTestServer(t)
	code, _ := doJSON(t, http.MethodGet, srv.URL+"/api/v1/projects/42", "")
	if code != http.StatusNotFound {
		t.Fatalf("应返回 404: %d", code)
	}
}

func itoa(v int64) string {
	return strings.TrimSpace(jsonNumber(v))
}

func jsonNumber(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

var _ = context.Background
