package api

import (
	"net/http"

	"gasguard/internal/domain"
	"gasguard/internal/httpx"
	"gasguard/internal/repository"
)

// reportIncident 人工上报异常。
func (s *Server) reportIncident(w http.ResponseWriter, r *http.Request) error {
	var i domain.Incident
	if err := httpx.Decode(r, &i); err != nil {
		return err
	}
	if err := s.incident.Report(r.Context(), &i, httpx.Actor(r)); err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, i)
	return nil
}

// listIncidents 分页查询异常。
func (s *Server) listIncidents(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	projectID, err := queryInt64(r, "project_id")
	if err != nil {
		return err
	}
	items, err := s.incident.List(r.Context(), repository.IncidentFilter{
		ProjectID:    projectID,
		Status:       r.URL.Query().Get("status"),
		IncidentType: r.URL.Query().Get("incident_type"),
	}, page.Cursor, page.Limit)
	if err != nil {
		return err
	}
	listResponse(w, items, page.Limit, func(e *domain.Incident) int64 { return e.ID })
	return nil
}

// handleIncident 处置异常。
func (s *Server) handleIncident(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	var body struct {
		versionBody
		Action     string `json:"action"`
		Resolution string `json:"resolution"`
	}
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	if err := body.validate(); err != nil {
		return err
	}
	if err := s.incident.Handle(r.Context(), id, body.Version, body.Action, body.Resolution, httpx.Actor(r)); err != nil {
		return err
	}
	i, err := s.incident.Get(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, i)
	return nil
}

// escalateIncident 人工升级异常。
func (s *Server) escalateIncident(w http.ResponseWriter, r *http.Request) error {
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
	if err := s.incident.Escalate(r.Context(), id, body.Version, httpx.Actor(r)); err != nil {
		return err
	}
	i, err := s.incident.Get(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, i)
	return nil
}
