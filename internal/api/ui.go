package api

import (
	"embed"
	"net/http"
)

//go:embed static
var staticFS embed.FS

// serveIndex 返回单页应用页面。
func (s *Server) serveIndex(w http.ResponseWriter, r *http.Request) error {
	data, err := staticFS.ReadFile("static/index.html")
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(data)
	return nil
}

// serveAppJS 返回前端脚本。
func (s *Server) serveAppJS(w http.ResponseWriter, r *http.Request) error {
	data, err := staticFS.ReadFile("static/app.js")
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	_, _ = w.Write(data)
	return nil
}

// serveAppCSS 返回样式表。
func (s *Server) serveAppCSS(w http.ResponseWriter, r *http.Request) error {
	data, err := staticFS.ReadFile("static/app.css")
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	_, _ = w.Write(data)
	return nil
}
