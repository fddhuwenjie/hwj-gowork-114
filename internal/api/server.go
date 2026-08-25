package api

import (
	"net/http"

	"gasguard/internal/httpx"
	"gasguard/internal/service"
)

// Server 聚合全部业务服务并注册路由。
type Server struct {
	env        *service.Env
	network    *service.NetworkService
	project    *service.ProjectService
	protection *service.ProtectionService
	briefing   *service.BriefingService
	outage     *service.OutageService
	monitor    *service.MonitorService
	incident   *service.IncidentService
	pressure   *service.PressureService
	restore    *service.RestoreService
	query      *service.QueryService
	router     *httpx.Router
	handler    http.Handler
}

// NewServer 构造服务并注册全部路由。
func NewServer(env *service.Env) *Server {
	s := &Server{
		env:        env,
		network:    service.NewNetworkService(env),
		project:    service.NewProjectService(env),
		protection: service.NewProtectionService(env),
		briefing:   service.NewBriefingService(env),
		outage:     service.NewOutageService(env),
		monitor:    service.NewMonitorService(env),
		incident:   service.NewIncidentService(env),
		pressure:   service.NewPressureService(env),
		restore:    service.NewRestoreService(env),
		query:      service.NewQueryService(env),
		router:     httpx.NewRouter(),
	}
	s.registerRoutes()
	s.handler = httpx.Middleware(env.Log, s.router)
	return s
}

// Handler 返回带中间件的 HTTP 处理器。
func (s *Server) Handler() http.Handler { return s.handler }

func (s *Server) registerRoutes() {
	r := s.router
	r.GET("/healthz", s.healthz)

	// 管网设施
	r.POST("/api/v1/segments", s.createSegment)
	r.GET("/api/v1/segments", s.listSegments)
	r.GET("/api/v1/segments/{id}", s.getSegment)
	r.PUT("/api/v1/segments/{id}", s.updateSegment)
	r.POST("/api/v1/segments/{id}/status", s.transitSegmentStatus)
	r.POST("/api/v1/valves", s.createValve)
	r.GET("/api/v1/valves", s.listValves)
	r.GET("/api/v1/valves/{id}", s.getValve)
	r.POST("/api/v1/valves/{id}/status", s.transitValveStatus)
	r.POST("/api/v1/stations", s.createStation)
	r.GET("/api/v1/stations", s.listStations)
	r.GET("/api/v1/stations/{id}", s.getStation)
	r.POST("/api/v1/stations/{id}/status", s.transitStationStatus)
	r.POST("/api/v1/archives", s.createArchive)
	r.GET("/api/v1/archives", s.listArchives)
	r.GET("/api/v1/archives/{id}", s.getArchive)
	r.PUT("/api/v1/archives/{id}", s.updateArchive)

	// 施工项目
	r.POST("/api/v1/projects", s.createProject)
	r.GET("/api/v1/projects", s.listProjects)
	r.GET("/api/v1/projects/{id}", s.getProject)
	r.POST("/api/v1/projects/{id}/file", s.fileProject)
	r.POST("/api/v1/projects/{id}/impact/compute", s.computeImpact)
	r.GET("/api/v1/projects/{id}/impact", s.getImpact)
	r.POST("/api/v1/projects/{id}/approve", s.approveProject)
	r.POST("/api/v1/projects/{id}/cancel", s.cancelProject)
	r.POST("/api/v1/projects/{id}/excavation/confirm", s.confirmExcavation)
	r.POST("/api/v1/projects/{id}/repair/start", s.startRepair)
	r.POST("/api/v1/projects/{id}/repair/complete", s.completeRepair)
	r.POST("/api/v1/projects/{id}/valve-reset", s.valveReset)
	r.POST("/api/v1/projects/{id}/close", s.closeProject)
	r.GET("/api/v1/projects/{id}/measures", s.listMeasures)
	r.POST("/api/v1/projects/{id}/measures/{mid}/done", s.markMeasureDone)

	// 保护方案
	r.POST("/api/v1/protection-plans", s.createPlan)
	r.GET("/api/v1/protection-plans", s.listPlans)
	r.GET("/api/v1/protection-plans/{id}", s.getPlan)
	r.POST("/api/v1/protection-plans/{id}/versions", s.createRuleVersion)
	r.GET("/api/v1/protection-plans/{id}/versions", s.listRuleVersions)
	r.POST("/api/v1/rule-versions/{id}/activate", s.activateRuleVersion)

	// 现场交底
	r.POST("/api/v1/briefings", s.createBriefing)
	r.POST("/api/v1/briefings/{id}/confirm", s.confirmBriefing)

	// 停气窗口
	r.POST("/api/v1/outage-windows", s.createOutageWindow)
	r.GET("/api/v1/outage-windows", s.listOutageWindows)
	r.POST("/api/v1/outage-windows/{id}/confirm", s.confirmOutageWindow)
	r.POST("/api/v1/outage-windows/{id}/end", s.endOutageWindow)
	r.POST("/api/v1/outage-windows/{id}/cancel", s.cancelOutageWindow)

	// 监测与气体检测
	r.POST("/api/v1/monitor-points", s.createMonitorPoint)
	r.GET("/api/v1/monitor-points", s.listMonitorPoints)
	r.POST("/api/v1/monitor-points/{id}/seal", s.sealMonitorPoint)
	r.POST("/api/v1/gas-readings", s.ingestReading)
	r.GET("/api/v1/gas-readings", s.listReadings)

	// 异常事件
	r.POST("/api/v1/incidents", s.reportIncident)
	r.GET("/api/v1/incidents", s.listIncidents)
	r.POST("/api/v1/incidents/{id}/handle", s.handleIncident)
	r.POST("/api/v1/incidents/{id}/escalate", s.escalateIncident)

	// 试压与复气
	r.POST("/api/v1/pressure-tests", s.createPressureTest)
	r.GET("/api/v1/pressure-tests", s.listPressureTests)
	r.POST("/api/v1/pressure-tests/{id}/review", s.reviewPressureTest)
	r.POST("/api/v1/restore-permits", s.applyPermit)
	r.GET("/api/v1/restore-permits/{id}", s.getPermit)
	r.POST("/api/v1/restore-permits/{id}/review", s.reviewPermit)
	r.POST("/api/v1/restore-permits/{id}/issue", s.issuePermit)

	// 专题查询与留痕
	r.GET("/api/v1/queries/impact-conflicts", s.queryImpactConflicts)
	r.GET("/api/v1/queries/gas-trend", s.queryGasTrend)
	r.GET("/api/v1/queries/protection-gaps", s.queryProtectionGaps)
	r.GET("/api/v1/queries/pending-pressure-segments", s.queryPendingPressure)
	r.GET("/api/v1/queries/restore-preconditions", s.queryRestorePreconditions)
	r.GET("/api/v1/snapshots", s.listSnapshots)
	r.GET("/api/v1/audit", s.listAudit)
	r.GET("/api/v1/jobs", s.listJobs)

	// Web 页面
	r.GET("/", s.serveIndex)
	r.GET("/static/app.js", s.serveAppJS)
	r.GET("/static/app.css", s.serveAppCSS)
}

// healthz 健康检查：探测数据库连通性。
func (s *Server) healthz(w http.ResponseWriter, r *http.Request) error {
	if err := s.env.DB.PingContext(r.Context()); err != nil {
		return httpx.Internal("数据库不可用: " + err.Error())
	}
	httpx.JSON(w, http.StatusOK, map[string]interface{}{
		"status": "ok",
		"time":   s.env.Clock.Now(),
	})
	return nil
}
