package jobs

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/repository"
)

// handleConstructionDueSoon 施工临期提醒：
// 到达开工前提醒时点时，对仍处于已审批/已交底的项目置提醒标记并写审计。
func (s *Scheduler) handleConstructionDueSoon(ctx context.Context, payload string) error {
	var p struct {
		ProjectID int64 `json:"project_id"`
	}
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return fmt.Errorf("jobs: 临期作业 payload 非法: %w", err)
	}
	now := s.clk.Now()
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		projectRepo := repository.NewProjectRepo(tx)
		project, err := projectRepo.GetByID(ctx, p.ProjectID)
		if err != nil {
			return err
		}
		if project.Terminal() || project.DueNotified {
			return nil // 已终结或已提醒，幂等跳过
		}
		if now.Before(project.StartAt.Add(-s.cfg.DueSoonLead)) {
			return fmt.Errorf("jobs: 临期作业提前触发，项目 %d 未到提醒时点", p.ProjectID)
		}
		if err := projectRepo.MarkDueNotified(ctx, p.ProjectID, now); err != nil {
			return err
		}
		s.log.Info("jobs: 施工临期提醒", "project_id", p.ProjectID, "start_at", project.StartAt)
		return s.env.Audit.Record(ctx, tx, "job", "project.due_soon", "project", p.ProjectID,
			map[string]interface{}{"start_at": project.StartAt, "status": project.Status})
	})
}

// handleMonitorTimeoutScan 监测超时扫描：
// 对处于施工全过程状态的项目，其 active 监测点超过阈值未上报即生成监测超时异常；
// 扫描完成后自动登记下一轮扫描作业（持久化，重启可恢复）。
func (s *Scheduler) handleMonitorTimeoutScan(ctx context.Context, payload string) error {
	now := s.clk.Now()
	err := s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		projects, err := repository.NewProjectRepo(tx).ListActive(ctx)
		if err != nil {
			return err
		}
		activeProjects := map[int64]bool{}
		for _, p := range projects {
			activeProjects[p.ID] = true
		}
		points, err := repository.NewMonitorRepo(tx).ListActivePoints(ctx)
		if err != nil {
			return err
		}
		readingRepo := repository.NewGasReadingRepo(tx)
		incidentRepo := repository.NewIncidentRepo(tx)
		for _, pt := range points {
			if !activeProjects[pt.ProjectID] {
				continue
			}
			if !pt.EffectiveAt(now) {
				continue
			}
			last, err := readingRepo.LastReadingAt(ctx, pt.ID)
			if err != nil {
				return err
			}
			base := pt.EffectiveFrom
			if last != nil {
				base = *last
			}
			if now.Sub(base) <= s.cfg.MonitorTimeout {
				continue
			}
			exists, err := incidentRepo.HasOpenOfType(ctx, pt.ProjectID, domain.IncidentMonitorTimeout, &pt.ID)
			if err != nil {
				return err
			}
			if exists {
				continue
			}
			incident := &domain.Incident{
				ProjectID:      pt.ProjectID,
				MonitorPointID: &pt.ID,
				IncidentType:   domain.IncidentMonitorTimeout,
				Level:          domain.IncidentMinor,
				Description:    fmt.Sprintf("监测点 %s 超过 %s 未上报数据", pt.Code, s.cfg.MonitorTimeout),
			}
			if err := incident.Validate(); err != nil {
				return err
			}
			if err := incidentRepo.Create(ctx, incident, now); err != nil {
				return err
			}
			s.log.Warn("jobs: 监测超时异常", "point_id", pt.ID, "incident_id", incident.ID)
			if err := s.env.Audit.Record(ctx, tx, "job", "incident.auto.monitor_timeout", "incident", incident.ID,
				map[string]interface{}{"point_id": pt.ID}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return s.reschedule(ctx, domain.JobTypeMonitorTimeoutScan, s.cfg.MonitorScanInterval)
}

// handleIncidentEscalateScan 异常升级扫描：
// open 状态超过阈值的异常自动升一级，并登记下一轮扫描。
func (s *Scheduler) handleIncidentEscalateScan(ctx context.Context, payload string) error {
	now := s.clk.Now()
	before := now.Add(-s.cfg.EscalateAfter)
	err := s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		incidentRepo := repository.NewIncidentRepo(tx)
		list, err := incidentRepo.ListEscalatable(ctx, before)
		if err != nil {
			return err
		}
		for _, i := range list {
			next, ok := i.Level.Next()
			if !ok {
				continue
			}
			if err := incidentRepo.Escalate(ctx, i.ID, next, now); err != nil {
				return err
			}
			s.log.Warn("jobs: 异常超时升级", "incident_id", i.ID, "to", next)
			if err := s.env.Audit.Record(ctx, tx, "job", "incident.auto.escalate", "incident", i.ID,
				map[string]interface{}{"from": i.Level, "to": next}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return s.reschedule(ctx, domain.JobTypeIncidentEscalate, s.cfg.EscalateScanInterval)
}

// handleOutageWindowScan 停气窗口扫描：
// 到点开始（confirmed → active）、到点结束（active/confirmed → ended，写快照与审计）；
// 扫描完成后登记下一轮。
func (s *Scheduler) handleOutageWindowScan(ctx context.Context, payload string) error {
	now := s.clk.Now()
	err := s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		outageRepo := repository.NewOutageRepo(tx)
		// 到点开始
		dueStart, err := outageRepo.ListDueStart(ctx, now)
		if err != nil {
			return err
		}
		for _, w := range dueStart {
			w.ActualStart = &now
			if err := outageRepo.UpdateStatus(ctx, w, domain.OutageActive, now); err != nil {
				return err
			}
			if err := s.env.Audit.Record(ctx, tx, "job", "outage.auto.start", "outage_window", w.ID, nil); err != nil {
				return err
			}
		}
		// 到点结束
		dueEnd, err := outageRepo.ListDueEnd(ctx, now)
		if err != nil {
			return err
		}
		for _, w := range dueEnd {
			w.ActualEnd = &now
			if w.ActualStart == nil && w.Status == domain.OutageActive {
				w.ActualStart = &now
			}
			if err := outageRepo.UpdateStatus(ctx, w, domain.OutageEnded, now); err != nil {
				return err
			}
			s.log.Info("jobs: 停气窗口自动结束", "window_id", w.ID)
			if err := s.env.Audit.Record(ctx, tx, "job", "outage.auto.end", "outage_window", w.ID, nil); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return s.reschedule(ctx, domain.JobTypeOutageWindowScan, s.cfg.OutageScanInterval)
}

// reschedule 为扫描类作业登记下一轮（持久化，保证重启后仍有后续扫描）。
func (s *Scheduler) reschedule(ctx context.Context, jobType string, interval time.Duration) error {
	now := s.clk.Now()
	_, err := repository.NewJobRepo(s.env.DB).Enqueue(ctx, jobType, "{}", now.Add(interval), s.cfg.JobMaxAttempts, now)
	return err
}
