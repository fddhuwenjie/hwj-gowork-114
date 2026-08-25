package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// MaxBodyBytes 限制请求体大小，防止异常大报文。
const MaxBodyBytes = 1 << 20

// JSON 以给定状态码输出 JSON 响应。
func JSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}

// Error 输出统一错误结构。
func Error(w http.ResponseWriter, err error) {
	ae := MapError(err)
	JSON(w, ae.Status, map[string]interface{}{"error": ae})
}

// Decode 解析 JSON 请求体；body 为空时返回 nil（允许无体请求）。
func Decode(r *http.Request, v interface{}) error {
	r.Body = http.MaxBytesReader(nil, r.Body, MaxBodyBytes)
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return BadRequest("请求体不是合法 JSON 或包含未知字段: " + err.Error())
	}
	return nil
}

// Actor 从请求头提取操作人，缺省 system。
func Actor(r *http.Request) string {
	a := r.Header.Get("X-Actor")
	if a == "" {
		return "system"
	}
	return a
}
