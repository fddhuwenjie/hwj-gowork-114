package api

import (
	"net/http"

	"gasguard/internal/domain"
	"gasguard/internal/httpx"
)

// createPlan 新建保护方案。
func (s *Server) createPlan(w http.ResponseWriter, r *http.Request) error {
	var p domain.ProtectionPlan
	if err := httpx.Decode(r, &p); err != nil {
		return err
	}
	if err := s.protection.CreatePlan(r.Context(), &p, httpx.Actor(r)); err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, p)
	return nil
}

// listPlans 分页查询方案。
func (s *Server) listPlans(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	items, err := s.protection.ListPlans(r.Context(), page.Cursor, page.Limit)
	if err != nil {
		return err
	}
	listResponse(w, items, page.Limit, func(e *domain.ProtectionPlan) int64 { return e.ID })
	return nil
}

// getPlan 方案详情。
func (s *Server) getPlan(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	p, err := s.protection.GetPlan(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, p)
	return nil
}

// createRuleVersion 新建规则版本。
func (s *Server) createRuleVersion(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	var body struct {
		Measures []string `json:"measures"`
	}
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	rv, err := s.protection.CreateRuleVersion(r.Context(), id, body.Measures, httpx.Actor(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, rv)
	return nil
}

// listRuleVersions 查询方案全部版本。
func (s *Server) listRuleVersions(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	items, err := s.protection.ListRuleVersions(r.Context(), id)
	if err != nil {
		return err
	}
	if items == nil {
		items = []*domain.RuleVersion{}
	}
	httpx.JSON(w, http.StatusOK, map[string]interface{}{"items": items})
	return nil
}

// activateRuleVersion 启用规则版本。
func (s *Server) activateRuleVersion(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	if err := s.protection.ActivateRuleVersion(r.Context(), id, httpx.Actor(r)); err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]interface{}{"activated": true, "rule_version_id": id})
	return nil
}
