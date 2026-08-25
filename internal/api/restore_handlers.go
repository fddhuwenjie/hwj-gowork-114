package api

import (
	"net/http"

	"gasguard/internal/httpx"
)

// applyPermit 申请复气许可。
func (s *Server) applyPermit(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		ProjectID int64  `json:"project_id"`
		Applicant string `json:"applicant"`
	}
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	permit, err := s.restore.Apply(r.Context(), body.ProjectID, body.Applicant, httpx.Actor(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, permit)
	return nil
}

// getPermit 许可详情。
func (s *Server) getPermit(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	permit, err := s.restore.Get(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, permit)
	return nil
}

// reviewPermit 复核许可（复核人≠申请人）。
func (s *Server) reviewPermit(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	var body struct {
		versionBody
		Reviewer   string `json:"reviewer"`
		Approve    bool   `json:"approve"`
		ReviewNote string `json:"review_note"`
	}
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	if err := body.validate(); err != nil {
		return err
	}
	if body.Reviewer == "" {
		return httpx.BadRequest("复核人 reviewer 必填")
	}
	if err := s.restore.Review(r.Context(), id, body.Version, body.Approve, body.Reviewer, body.ReviewNote); err != nil {
		return err
	}
	permit, err := s.restore.Get(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, permit)
	return nil
}

// issuePermit 签发许可。
func (s *Server) issuePermit(w http.ResponseWriter, r *http.Request) error {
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
	if err := s.restore.Issue(r.Context(), id, body.Version, httpx.Actor(r)); err != nil {
		return err
	}
	permit, err := s.restore.Get(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, permit)
	return nil
}
