package service

import (
	"context"
	"sort"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/repository"
)

// QueryService 承载五类专题查询：影响冲突、气体趋势、保护缺口、待试压区段、复气前置条件。
type QueryService struct {
	env *Env
}

// NewQueryService 构造服务。
func NewQueryService(env *Env) *QueryService { return &QueryService{env: env} }

// ImpactConflictReport 为施工影响冲突查询结果。
type ImpactConflictReport struct {
	ProjectID           int64                `json:"project_id"`
	SharedSegmentIDs    []int64              `json:"shared_segment_ids"`
	ConflictingProjects []ConflictingProject `json:"conflicting_projects"`
	WindowConflicts     []ConflictInfo       `json:"window_conflicts"`
}

// ConflictingProject 为与本项目共享影响管段的其他项目。
type ConflictingProject struct {
	ProjectID int64  `json:"project_id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	Status    string `json:"status"`
}

// ImpactConflicts 查询指定项目的影响冲突：
//  1. 与其他项目冻结影响区段的交集；
//  2. 本项目各影响管段上与其他项目的停气窗口时间重叠情况。
func (s *QueryService) ImpactConflicts(ctx context.Context, projectID int64) (*ImpactConflictReport, error) {
	projectRepo := repository.NewProjectRepo(s.env.DB)
	if _, err := projectRepo.GetByID(ctx, projectID); err != nil {
		return nil, err
	}
	impactRepo := repository.NewImpactRepo(s.env.DB)
	segIDs, err := impactRepo.SegmentIDsByProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	report := &ImpactConflictReport{ProjectID: projectID}
	// 1. 区段交集
	otherProjects := map[int64]bool{}
	var shared []int64
	for _, segID := range segIDs {
		others, err := impactRepo.ProjectsBySegment(ctx, segID, projectID)
		if err != nil {
			return nil, err
		}
		if len(others) > 0 {
			shared = append(shared, segID)
			for _, id := range others {
				otherProjects[id] = true
			}
		}
	}
	sort.Slice(shared, func(i, j int) bool { return shared[i] < shared[j] })
	report.SharedSegmentIDs = shared
	for id := range otherProjects {
		op, err := projectRepo.GetByID(ctx, id)
		if err != nil {
			continue
		}
		if op.Terminal() {
			continue
		}
		report.ConflictingProjects = append(report.ConflictingProjects, ConflictingProject{
			ProjectID: op.ID, Code: op.Code, Name: op.Name, Status: string(op.Status),
		})
	}
	sort.Slice(report.ConflictingProjects, func(i, j int) bool {
		return report.ConflictingProjects[i].ProjectID < report.ConflictingProjects[j].ProjectID
	})
	// 2. 窗口冲突：本项目窗口 vs 同/邻管段其他项目窗口
	outageSvc := NewOutageService(s.env)
	wins, err := repository.NewOutageRepo(s.env.DB).List(ctx, repository.OutageFilter{ProjectID: projectID}, 0, 1000)
	if err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	for _, w := range wins {
		if w.Status != domain.OutagePlanned && w.Status != domain.OutageConfirmed && w.Status != domain.OutageActive {
			continue
		}
		conflicts, err := outageSvc.FindConflictsPublic(ctx, w.SegmentID, w.PlannedStart, w.PlannedEnd, w.ID)
		if err != nil {
			return nil, err
		}
		for _, c := range conflicts {
			if seen[c.WindowID] {
				continue
			}
			seen[c.WindowID] = true
			report.WindowConflicts = append(report.WindowConflicts, c)
		}
	}
	return report, nil
}

// GasTrend 查询监测点异常气体趋势。
func (s *QueryService) GasTrend(ctx context.Context, pointID int64, from, to time.Time) (*domain.GasTrend, error) {
	if _, err := repository.NewMonitorRepo(s.env.DB).GetByID(ctx, pointID); err != nil {
		return nil, err
	}
	readings, err := repository.NewGasReadingRepo(s.env.DB).ListByPointRange(ctx, pointID, from, to)
	if err != nil {
		return nil, err
	}
	var drs []domain.GasReading
	for _, r := range readings {
		drs = append(drs, *r)
	}
	trend := domain.AnalyzeGasTrend(pointID, from, to, drs)
	return &trend, nil
}

// ProtectionGap 为单个项目的保护措施缺口。
type ProtectionGap struct {
	ProjectID       int64                    `json:"project_id"`
	ProjectCode     string                   `json:"project_code"`
	ProjectStatus   string                   `json:"project_status"`
	MissingMeasures []*domain.ProjectMeasure `json:"missing_measures"`
}

// ProtectionGaps 查询保护措施缺口；projectID 为 0 时扫描全部进行中项目。
func (s *QueryService) ProtectionGaps(ctx context.Context, projectID int64) ([]ProtectionGap, error) {
	protectionRepo := repository.NewProtectionRepo(s.env.DB)
	projectRepo := repository.NewProjectRepo(s.env.DB)
	var projectIDs []int64
	if projectID > 0 {
		projectIDs = []int64{projectID}
	} else {
		ids, err := protectionRepo.ListProjectsWithGaps(ctx)
		if err != nil {
			return nil, err
		}
		projectIDs = ids
	}
	var out []ProtectionGap
	for _, pid := range projectIDs {
		p, err := projectRepo.GetByID(ctx, pid)
		if err != nil {
			return nil, err
		}
		if p.Terminal() {
			continue
		}
		measures, err := protectionRepo.ListMeasures(ctx, pid)
		if err != nil {
			return nil, err
		}
		gap := ProtectionGap{ProjectID: pid, ProjectCode: p.Code, ProjectStatus: string(p.Status)}
		for _, m := range measures {
			if m.Required && !m.Done {
				gap.MissingMeasures = append(gap.MissingMeasures, m)
			}
		}
		if len(gap.MissingMeasures) > 0 {
			out = append(out, gap)
		}
	}
	return out, nil
}

// PendingPressureReport 为待试压区段查询结果。
type PendingPressureReport struct {
	ProjectID         int64   `json:"project_id"`
	ProjectCode       string  `json:"project_code"`
	DamagedSegmentIDs []int64 `json:"damaged_segment_ids"`
	PendingSegmentIDs []int64 `json:"pending_segment_ids"`
}

// PendingPressureSegments 查询待试压区段；projectID 为 0 时扫描全部进行中项目。
func (s *QueryService) PendingPressureSegments(ctx context.Context, projectID int64) ([]PendingPressureReport, error) {
	projectRepo := repository.NewProjectRepo(s.env.DB)
	incidentRepo := repository.NewIncidentRepo(s.env.DB)
	pressureRepo := repository.NewPressureTestRepo(s.env.DB)
	var projects []*domain.Project
	if projectID > 0 {
		p, err := projectRepo.GetByID(ctx, projectID)
		if err != nil {
			return nil, err
		}
		projects = []*domain.Project{p}
	} else {
		var err error
		projects, err = projectRepo.ListActive(ctx)
		if err != nil {
			return nil, err
		}
	}
	var out []PendingPressureReport
	for _, p := range projects {
		damaged, err := incidentRepo.DamagedSegmentIDs(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		tests, err := pressureRepo.ListByProject(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		var dtests []domain.PressureTest
		for _, t := range tests {
			dtests = append(dtests, *t)
		}
		pending := domain.PendingPressureSegments(damaged, dtests)
		if len(pending) > 0 {
			out = append(out, PendingPressureReport{
				ProjectID: p.ID, ProjectCode: p.Code,
				DamagedSegmentIDs: damaged, PendingSegmentIDs: pending,
			})
		}
	}
	return out, nil
}

// RestorePreconditions 查询复气前置条件逐项检查结果。
func (s *QueryService) RestorePreconditions(ctx context.Context, projectID int64) ([]domain.PrecondItem, error) {
	return NewRestoreService(s.env).CheckPreconditions(ctx, s.env.DB, projectID)
}
