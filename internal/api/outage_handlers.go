package api

import (
	"net/http"

	"gasguard/internal/domain"
	"gasguard/internal/httpx"
	"gasguard/internal/repository"
)

// createOutageWindow 计划停气窗口。
func (s *Server) createOutageWindow(w http.ResponseWriter, r *http.Request) error {
	var win domain.OutageWindow
	if err := httpx.Decode(r, &win); err != nil {
		return err
	}
	if err := s.outage.Create(r.Context(), &win, httpx.Actor(r)); err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, win)
	return nil
}

// listOutageWindows 分页查询停气窗口。
func (s *Server) listOutageWindows(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	projectID, err := queryInt64(r, "project_id")
	if err != nil {
		return err
	}
	segmentID, err := queryInt64(r, "segment_id")
	if err != nil {
		return err
	}
	items, err := s.outage.List(r.Context(), repository.OutageFilter{
		ProjectID: projectID,
		SegmentID: segmentID,
		Status:    r.URL.Query().Get("status"),
	}, page.Cursor, page.Limit)
	if err != nil {
		return err
	}
	listResponse(w, items, page.Limit, func(e *domain.OutageWindow) int64 { return e.ID })
	return nil
}

// outageAction 停气窗口动作公共包装。
func (s *Server) outageAction(w http.ResponseWriter, r *http.Request, fn func(id, version int64, actor string) error) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	var body versionBody
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	if err := body.validate(); err != nil {
		return err
	}
	if err := fn(id, body.Version, httpx.Actor(r)); err != nil {
		return err
	}
	win, err := s.outage.Get(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, win)
	return nil
}

// confirmOutageWindow 确认窗口（与保护方案启用同事务）。
func (s *Server) confirmOutageWindow(w http.ResponseWriter, r *http.Request) error {
	return s.outageAction(w, r, func(id, version int64, actor string) error {
		return s.outage.Confirm(r.Context(), id, version, actor)
	})
}

// endOutageWindow 手工结束窗口。
func (s *Server) endOutageWindow(w http.ResponseWriter, r *http.Request) error {
	return s.outageAction(w, r, func(id, version int64, actor string) error {
		return s.outage.End(r.Context(), id, version, actor)
	})
}

// cancelOutageWindow 取消窗口。
func (s *Server) cancelOutageWindow(w http.ResponseWriter, r *http.Request) error {
	return s.outageAction(w, r, func(id, version int64, actor string) error {
		return s.outage.Cancel(r.Context(), id, version, actor)
	})
}
