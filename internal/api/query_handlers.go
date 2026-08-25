package api

import (
	"net/http"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/httpx"
	"gasguard/internal/repository"
	"gasguard/internal/service"
)

// queryImpactConflicts 施工影响冲突查询。
func (s *Server) queryImpactConflicts(w http.ResponseWriter, r *http.Request) error {
	projectID, err := queryInt64(r, "project_id")
	if err != nil {
		return err
	}
	if projectID <= 0 {
		return httpx.BadRequest("必须指定 project_id")
	}
	report, err := s.query.ImpactConflicts(r.Context(), projectID)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, report)
	return nil
}

// queryGasTrend 异常气体趋势查询。
func (s *Server) queryGasTrend(w http.ResponseWriter, r *http.Request) error {
	pointID, err := queryInt64(r, "point_id")
	if err != nil {
		return err
	}
	if pointID <= 0 {
		return httpx.BadRequest("必须指定 point_id")
	}
	q := r.URL.Query()
	from := time.Time{}
	to := s.env.Clock.Now()
	if v := q.Get("from"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return httpx.BadRequest("from 时间格式非法，应为 RFC3339")
		}
		from = t
	}
	if v := q.Get("to"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return httpx.BadRequest("to 时间格式非法，应为 RFC3339")
		}
		to = t
	}
	trend, err := s.query.GasTrend(r.Context(), pointID, from, to)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, trend)
	return nil
}

// queryProtectionGaps 保护措施缺口查询。
func (s *Server) queryProtectionGaps(w http.ResponseWriter, r *http.Request) error {
	projectID, err := queryInt64(r, "project_id")
	if err != nil {
		return err
	}
	gaps, err := s.query.ProtectionGaps(r.Context(), projectID)
	if err != nil {
		return err
	}
	if gaps == nil {
		gaps = []service.ProtectionGap{}
	}
	httpx.JSON(w, http.StatusOK, map[string]interface{}{"items": gaps})
	return nil
}

// queryPendingPressure 待试压区段查询。
func (s *Server) queryPendingPressure(w http.ResponseWriter, r *http.Request) error {
	projectID, err := queryInt64(r, "project_id")
	if err != nil {
		return err
	}
	reports, err := s.query.PendingPressureSegments(r.Context(), projectID)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]interface{}{"items": reports})
	return nil
}

// queryRestorePreconditions 复气前置条件查询。
func (s *Server) queryRestorePreconditions(w http.ResponseWriter, r *http.Request) error {
	projectID, err := queryInt64(r, "project_id")
	if err != nil {
		return err
	}
	if projectID <= 0 {
		return httpx.BadRequest("必须指定 project_id")
	}
	items, err := s.query.RestorePreconditions(r.Context(), projectID)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]interface{}{
		"project_id": projectID,
		"items":      items,
		"all_pass":   allPass(items),
	})
	return nil
}

func allPass(items []domain.PrecondItem) bool {
	for _, it := range items {
		if !it.Pass {
			return false
		}
	}
	return true
}

// listSnapshots 状态快照分页查询。
func (s *Server) listSnapshots(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	entityID, err := queryInt64(r, "entity_id")
	if err != nil {
		return err
	}
	projectID, err := queryInt64(r, "project_id")
	if err != nil {
		return err
	}
	items, err := repository.NewSnapshotRepo(s.env.DB).List(r.Context(), repository.SnapshotFilter{
		EntityType: r.URL.Query().Get("entity_type"),
		EntityID:   entityID,
		ProjectID:  projectID,
	}, page.Cursor, page.Limit)
	if err != nil {
		return err
	}
	listResponse(w, items, page.Limit, func(e *domain.Snapshot) int64 { return e.ID })
	return nil
}

// listAudit 审计分页查询。
func (s *Server) listAudit(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	entityID, err := queryInt64(r, "entity_id")
	if err != nil {
		return err
	}
	items, err := repository.NewAuditRepo(s.env.DB).List(r.Context(), repository.AuditFilter{
		EntityType: r.URL.Query().Get("entity_type"),
		EntityID:   entityID,
	}, page.Cursor, page.Limit)
	if err != nil {
		return err
	}
	listResponse(w, items, page.Limit, func(e *domain.AuditEntry) int64 { return e.ID })
	return nil
}

// listJobs 后台作业分页查询。
func (s *Server) listJobs(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	items, err := repository.NewJobRepo(s.env.DB).List(r.Context(), repository.JobFilter{
		Status:  r.URL.Query().Get("status"),
		JobType: r.URL.Query().Get("job_type"),
	}, page.Cursor, page.Limit)
	if err != nil {
		return err
	}
	listResponse(w, items, page.Limit, func(e *domain.Job) int64 { return e.ID })
	return nil
}
