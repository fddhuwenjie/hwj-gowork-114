package api

import (
	"net/http"

	"gasguard/internal/domain"
	"gasguard/internal/httpx"
	"gasguard/internal/repository"
)

// createPressureTest 登记试压记录。
func (s *Server) createPressureTest(w http.ResponseWriter, r *http.Request) error {
	var t domain.PressureTest
	if err := httpx.Decode(r, &t); err != nil {
		return err
	}
	if err := s.pressure.Create(r.Context(), &t, httpx.Actor(r)); err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, t)
	return nil
}

// listPressureTests 分页查询试压记录。
func (s *Server) listPressureTests(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	projectID, err := queryInt64(r, "project_id")
	if err != nil {
		return err
	}
	items, err := s.pressure.List(r.Context(), repository.PressureFilter{ProjectID: projectID}, page.Cursor, page.Limit)
	if err != nil {
		return err
	}
	listResponse(w, items, page.Limit, func(e *domain.PressureTest) int64 { return e.ID })
	return nil
}

// reviewPressureTest 复核试压记录。
func (s *Server) reviewPressureTest(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	var body struct {
		versionBody
		Conclusion string `json:"conclusion"`
		ReviewNote string `json:"review_note"`
	}
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	if err := body.validate(); err != nil {
		return err
	}
	var pass bool
	switch body.Conclusion {
	case "pass":
		pass = true
	case "fail":
		pass = false
	default:
		return httpx.BadRequest("conclusion 必须为 pass 或 fail")
	}
	advanced, err := s.pressure.Review(r.Context(), id, body.Version, pass, body.ReviewNote, httpx.Actor(r))
	if err != nil {
		return err
	}
	t, err := s.pressure.Get(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]interface{}{
		"test": t, "project_advanced_to_restore_review": advanced,
	})
	return nil
}
