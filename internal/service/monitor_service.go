package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"gasguard/internal/domain"
	"gasguard/internal/repository"
)

// MonitorService 负责监测点布设/封存与气体检测采集。
type MonitorService struct {
	env *Env
}

// NewMonitorService 构造服务。
func NewMonitorService(env *Env) *MonitorService { return &MonitorService{env: env} }

// CreatePoint 新建监测点：必须挂接有效项目，且生效区间覆盖施工全过程。
func (s *MonitorService) CreatePoint(ctx context.Context, m *domain.MonitorPoint, actor string) error {
	if err := m.Validate(); err != nil {
		return err
	}
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		p, err := repository.NewProjectRepo(tx).GetByID(ctx, m.ProjectID)
		if err != nil {
			return err
		}
		if p.Terminal() {
			return domain.Conflictf("项目已终结，不能新增监测点")
		}
		if _, err := repository.NewSegmentRepo(tx).GetByID(ctx, m.SegmentID); err != nil {
			return err
		}
		if !m.CoversProject(p) {
			return domain.Conflictf("监测点生效区间必须覆盖施工计划工期")
		}
		if err := repository.NewMonitorRepo(tx).Create(ctx, m, s.env.Clock.Now()); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "monitor.create", "monitor_point", m.ID, map[string]string{"code": m.Code})
	})
}

// GetPoint 查询监测点。
func (s *MonitorService) GetPoint(ctx context.Context, id int64) (*domain.MonitorPoint, error) {
	return repository.NewMonitorRepo(s.env.DB).GetByID(ctx, id)
}

// ListPoints 分页查询监测点。
func (s *MonitorService) ListPoints(ctx context.Context, f repository.MonitorFilter, cursor int64, limit int) ([]*domain.MonitorPoint, error) {
	return repository.NewMonitorRepo(s.env.DB).List(ctx, f, cursor, limit+1)
}

// SealPoint 封存监测点：与异常事件生成在同一事务内完成（任一失败整体回滚）。
func (s *MonitorService) SealPoint(ctx context.Context, id, version int64, reason, actor string) error {
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		monitorRepo := repository.NewMonitorRepo(tx)
		pt, err := monitorRepo.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if pt.Version != version {
			return domain.ErrVersionConflict
		}
		if pt.Status != domain.MonitorActive {
			return domain.Conflictf("仅有效状态的监测点可以封存")
		}
		if err := monitorRepo.UpdateStatus(ctx, id, version, domain.MonitorSealed, s.env.Clock.Now()); err != nil {
			return err
		}
		incident := &domain.Incident{
			ProjectID:      pt.ProjectID,
			MonitorPointID: &pt.ID,
			IncidentType:   domain.IncidentProtectionMissing,
			Level:          domain.IncidentMajor,
			Description:    fmt.Sprintf("监测点 %s 封存：%s", pt.Code, reason),
		}
		if err := incident.Validate(); err != nil {
			return err
		}
		if err := repository.NewIncidentRepo(tx).Create(ctx, incident, s.env.Clock.Now()); err != nil {
			return err
		}
		pt.Status = domain.MonitorSealed
		pt.Version++
		if err := s.env.snapshot(ctx, tx, "monitor_point", id, &pt.ProjectID, "monitor.seal", pt); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "monitor.seal", "monitor_point", id,
			map[string]interface{}{"incident_id": incident.ID})
	})
}

// IngestResult 为读数上报结果。
type IngestResult struct {
	Reading    *domain.GasReading `json:"reading"`
	Duplicated bool               `json:"duplicated"`
}

// IngestReading 采集气体检测读数：
//  1. 幂等键重复直接返回首次记录；
//  2. 判级（normal/warning/alarm）；
//  3. 迟到判定（传输迟到或许可已签发），迟到数据仅存档不触发异常；
//  4. 非迟到报警读数同事务自动生成气体报警异常。
func (s *MonitorService) IngestReading(ctx context.Context, g *domain.GasReading, actor string) (*IngestResult, error) {
	if err := g.Validate(); err != nil {
		return nil, err
	}
	if g.IdemKey != "" {
		if old, err := repository.NewGasReadingRepo(s.env.DB).GetByIdemKey(ctx, g.IdemKey); err == nil {
			return &IngestResult{Reading: old, Duplicated: true}, nil
		}
	}
	now := s.env.Clock.Now()
	g.ReceivedAt = now
	res := &IngestResult{}
	err := s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		pt, err := repository.NewMonitorRepo(tx).GetByID(ctx, g.PointID)
		if err != nil {
			return err
		}
		g.ProjectID = pt.ProjectID
		g.Status = domain.Classify(g.GasPPM, s.env.Cfg.GasWarnPPM, s.env.Cfg.GasAlarmPPM)
		// 迟到判定：接收-测量差超阈值，或接收时许可已签发
		g.IsLate = now.Sub(g.MeasuredAt) > s.env.Cfg.MonitorLateAfter
		if !g.IsLate {
			issuedAt, err := repository.NewRestorePermitRepo(tx).LatestIssuedAt(ctx, pt.ProjectID)
			if err != nil {
				return err
			}
			if issuedAt != nil && now.After(*issuedAt) {
				g.IsLate = true
			}
		}
		readingRepo := repository.NewGasReadingRepo(tx)
		if err := readingRepo.Create(ctx, g, now); err != nil {
			if errors.Is(err, repository.ErrDuplicateKey) {
				old, gerr := readingRepo.GetByIdemKey(ctx, g.IdemKey)
				if gerr != nil {
					return gerr
				}
				res.Reading = old
				res.Duplicated = true
				return nil
			}
			return err
		}
		res.Reading = g
		// 非迟到报警读数 → 自动生成异常（同事务）
		if g.Status == domain.ReadingAlarm && !g.IsLate {
			incidentRepo := repository.NewIncidentRepo(tx)
			exists, err := incidentRepo.HasOpenOfType(ctx, pt.ProjectID, domain.IncidentGasAlarm, &pt.ID)
			if err != nil {
				return err
			}
			if !exists {
				incident := &domain.Incident{
					ProjectID:      pt.ProjectID,
					MonitorPointID: &pt.ID,
					IncidentType:   domain.IncidentGasAlarm,
					Level:          domain.IncidentMajor,
					Description:    fmt.Sprintf("监测点 %s 气体浓度 %.1f ppm 达到报警阈值", pt.Code, g.GasPPM),
				}
				if err := incident.Validate(); err != nil {
					return err
				}
				if err := incidentRepo.Create(ctx, incident, now); err != nil {
					return err
				}
				if err := s.env.audit(ctx, tx, actor, "incident.auto.gas_alarm", "incident", incident.ID,
					map[string]interface{}{"reading_id": g.ID}); err != nil {
					return err
				}
			}
		}
		return s.env.audit(ctx, tx, actor, "reading.ingest", "gas_reading", g.ID,
			map[string]interface{}{"status": g.Status, "is_late": g.IsLate})
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// ListReadings 分页查询读数。
func (s *MonitorService) ListReadings(ctx context.Context, f repository.ReadingFilter, cursor int64, limit int) ([]*domain.GasReading, error) {
	return repository.NewGasReadingRepo(s.env.DB).List(ctx, f, cursor, limit+1)
}
