package api

import (
	"net/http"

	"gasguard/internal/domain"
	"gasguard/internal/httpx"
)

// createBriefing 创建现场交底。
func (s *Server) createBriefing(w http.ResponseWriter, r *http.Request) error {
	var b domain.SiteBriefing
	if err := httpx.Decode(r, &b); err != nil {
		return err
	}
	if err := s.briefing.Create(r.Context(), &b, httpx.Actor(r)); err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, b)
	return nil
}

// confirmBriefing 幂等确认交底。
func (s *Server) confirmBriefing(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	var body struct {
		IdemKey        string `json:"idem_key"`
		ConfirmedBy    string `json:"confirmed_by"`
		ProjectVersion int64  `json:"project_version"`
	}
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	if body.ProjectVersion <= 0 {
		return httpx.BadRequest("必须携带项目乐观锁版本号 project_version")
	}
	actor := body.ConfirmedBy
	if actor == "" {
		actor = httpx.Actor(r)
	}
	res, err := s.briefing.Confirm(r.Context(), id, body.ProjectVersion, body.IdemKey, actor)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, res)
	return nil
}
