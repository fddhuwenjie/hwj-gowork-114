package api

import (
	"net/http"

	"gasguard/internal/domain"
	"gasguard/internal/httpx"
	"gasguard/internal/repository"
)

// createProject 创建施工项目草稿。
func (s *Server) createProject(w http.ResponseWriter, r *http.Request) error {
	var p domain.Project
	if err := httpx.Decode(r, &p); err != nil {
		return err
	}
	if err := s.project.Create(r.Context(), &p, httpx.Actor(r)); err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, p)
	return nil
}

// listProjects 分页查询项目。
func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	items, err := s.project.List(r.Context(), repository.ProjectFilter{
		Status: r.URL.Query().Get("status"),
	}, page.Cursor, page.Limit)
	if err != nil {
		return err
	}
	listResponse(w, items, page.Limit, func(e *domain.Project) int64 { return e.ID })
	return nil
}

// getProject 项目详情。
func (s *Server) getProject(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	p, err := s.project.Get(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, p)
	return nil
}

// fileProject 提交备案。
func (s *Server) fileProject(w http.ResponseWriter, r *http.Request) error {
	return s.projectAction(w, r, func(id int64, v int64, actor string) error {
		return s.project.File(r.Context(), id, v, actor)
	})
}

// computeImpact 计算影响区段。
func (s *Server) computeImpact(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	items, err := s.project.ComputeImpact(r.Context(), id, httpx.Actor(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]interface{}{"items": items, "count": len(items)})
	return nil
}

// getImpact 查询影响区段。
func (s *Server) getImpact(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	if _, err := s.project.Get(r.Context(), id); err != nil {
		return err
	}
	items, err := repository.NewImpactRepo(s.env.DB).ListByProject(r.Context(), id)
	if err != nil {
		return err
	}
	if items == nil {
		items = []*domain.ImpactWithSegment{}
	}
	httpx.JSON(w, http.StatusOK, map[string]interface{}{"items": items, "count": len(items)})
	return nil
}

// approveProject 审批并冻结。
func (s *Server) approveProject(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	var body struct {
		versionBody
		RuleVersionID int64            `json:"rule_version_id"`
		RiskLevel     domain.RiskLevel `json:"risk_level"`
	}
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	if err := body.validate(); err != nil {
		return err
	}
	if body.RuleVersionID <= 0 {
		return httpx.BadRequest("必须指定保护规则版本 rule_version_id")
	}
	if err := s.project.Approve(r.Context(), id, body.Version, body.RuleVersionID, body.RiskLevel, httpx.Actor(r)); err != nil {
		return err
	}
	p, err := s.project.Get(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, p)
	return nil
}

// cancelProject 取消项目。
func (s *Server) cancelProject(w http.ResponseWriter, r *http.Request) error {
	return s.projectAction(w, r, func(id int64, v int64, actor string) error {
		return s.project.Cancel(r.Context(), id, v, actor)
	})
}

// confirmExcavation 开挖确认（幂等）。
func (s *Server) confirmExcavation(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	var body struct {
		versionBody
		IdemKey string `json:"idem_key"`
	}
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	if err := body.validate(); err != nil {
		return err
	}
	duplicated, err := s.project.ExcavationConfirm(r.Context(), id, body.Version, body.IdemKey, httpx.Actor(r))
	if err != nil {
		return err
	}
	p, err := s.project.Get(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]interface{}{"project": p, "duplicated": duplicated})
	return nil
}

// startRepair 进入修复中。
func (s *Server) startRepair(w http.ResponseWriter, r *http.Request) error {
	return s.projectAction(w, r, func(id int64, v int64, actor string) error {
		return s.project.StartRepair(r.Context(), id, v, actor)
	})
}

// completeRepair 修复完成进入试压中。
func (s *Server) completeRepair(w http.ResponseWriter, r *http.Request) error {
	return s.projectAction(w, r, func(id int64, v int64, actor string) error {
		return s.project.CompleteRepair(r.Context(), id, v, actor)
	})
}

// valveReset 阀门复位登记。
func (s *Server) valveReset(w http.ResponseWriter, r *http.Request) error {
	return s.projectAction(w, r, func(id int64, v int64, actor string) error {
		return s.project.ValveReset(r.Context(), id, v, actor)
	})
}

// closeProject 关闭项目。
func (s *Server) closeProject(w http.ResponseWriter, r *http.Request) error {
	return s.projectAction(w, r, func(id int64, v int64, actor string) error {
		return s.project.Close(r.Context(), id, v, actor)
	})
}

// projectAction 为带版本号的项目动作公共包装。
func (s *Server) projectAction(w http.ResponseWriter, r *http.Request, fn func(id, version int64, actor string) error) error {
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
	p, err := s.project.Get(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, p)
	return nil
}

// listMeasures 查询项目保护措施。
func (s *Server) listMeasures(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	items, err := s.protection.ListMeasures(r.Context(), id)
	if err != nil {
		return err
	}
	if items == nil {
		items = []*domain.ProjectMeasure{}
	}
	httpx.JSON(w, http.StatusOK, map[string]interface{}{"items": items})
	return nil
}

// markMeasureDone 标记措施完成。
func (s *Server) markMeasureDone(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	mid, err := httpx.ParamID(r, "mid")
	if err != nil {
		return err
	}
	if err := s.protection.MarkMeasureDone(r.Context(), id, mid, httpx.Actor(r)); err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]interface{}{"done": true})
	return nil
}
