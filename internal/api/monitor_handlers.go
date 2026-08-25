package api

import (
	"net/http"

	"gasguard/internal/domain"
	"gasguard/internal/httpx"
	"gasguard/internal/repository"
)

// createMonitorPoint 新建监测点。
func (s *Server) createMonitorPoint(w http.ResponseWriter, r *http.Request) error {
	var m domain.MonitorPoint
	if err := httpx.Decode(r, &m); err != nil {
		return err
	}
	if err := s.monitor.CreatePoint(r.Context(), &m, httpx.Actor(r)); err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, m)
	return nil
}

// listMonitorPoints 分页查询监测点。
func (s *Server) listMonitorPoints(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	projectID, err := queryInt64(r, "project_id")
	if err != nil {
		return err
	}
	items, err := s.monitor.ListPoints(r.Context(), repository.MonitorFilter{
		ProjectID: projectID,
		Status:    r.URL.Query().Get("status"),
	}, page.Cursor, page.Limit)
	if err != nil {
		return err
	}
	listResponse(w, items, page.Limit, func(e *domain.MonitorPoint) int64 { return e.ID })
	return nil
}

// sealMonitorPoint 封存监测点（与异常生成同事务）。
func (s *Server) sealMonitorPoint(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	var body struct {
		versionBody
		Reason string `json:"reason"`
	}
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	if err := body.validate(); err != nil {
		return err
	}
	if err := s.monitor.SealPoint(r.Context(), id, body.Version, body.Reason, httpx.Actor(r)); err != nil {
		return err
	}
	pt, err := s.monitor.GetPoint(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, pt)
	return nil
}

// ingestReading 上报气体检测读数。
func (s *Server) ingestReading(w http.ResponseWriter, r *http.Request) error {
	var g domain.GasReading
	if err := httpx.Decode(r, &g); err != nil {
		return err
	}
	res, err := s.monitor.IngestReading(r.Context(), &g, httpx.Actor(r))
	if err != nil {
		return err
	}
	status := http.StatusCreated
	if res.Duplicated {
		status = http.StatusOK
	}
	httpx.JSON(w, status, res)
	return nil
}

// listReadings 分页查询读数。
func (s *Server) listReadings(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	pointID, err := queryInt64(r, "point_id")
	if err != nil {
		return err
	}
	projectID, err := queryInt64(r, "project_id")
	if err != nil {
		return err
	}
	items, err := s.monitor.ListReadings(r.Context(), repository.ReadingFilter{
		PointID:   pointID,
		ProjectID: projectID,
		Status:    r.URL.Query().Get("status"),
	}, page.Cursor, page.Limit)
	if err != nil {
		return err
	}
	listResponse(w, items, page.Limit, func(e *domain.GasReading) int64 { return e.ID })
	return nil
}
