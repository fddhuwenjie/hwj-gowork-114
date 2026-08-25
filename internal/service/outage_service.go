package service

import (
	"context"
	"database/sql"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/repository"
	"gasguard/internal/store"
)

// OutageService 负责停气窗口计划、冲突检测、确认与结束。
type OutageService struct {
	env *Env
}

// NewOutageService 构造服务。
func NewOutageService(env *Env) *OutageService { return &OutageService{env: env} }

// ConflictInfo 为冲突明细。
type ConflictInfo struct {
	WindowID  int64  `json:"window_id"`
	ProjectID int64  `json:"project_id"`
	SegmentID int64  `json:"segment_id"`
	Status    string `json:"status"`
	Start     string `json:"planned_start"`
	End       string `json:"planned_end"`
	Relation  string `json:"relation"` // same_segment / adjacent_segment
}

// Create 计划停气窗口：
//  1. 管段须在项目冻结影响范围内；
//  2. 与本管段及阀门相邻管段上的活动窗口时间不得重叠。
func (s *OutageService) Create(ctx context.Context, w *domain.OutageWindow, actor string) error {
	if err := w.Validate(); err != nil {
		return err
	}
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		p, err := repository.NewProjectRepo(tx).GetByID(ctx, w.ProjectID)
		if err != nil {
			return err
		}
		if p.Terminal() {
			return domain.Conflictf("项目已终结，不能新增停气窗口")
		}
		if !p.ImpactFrozen {
			return domain.Conflictf("项目影响范围未冻结（未审批），不能安排停气")
		}
		impactRepo := repository.NewImpactRepo(tx)
		segIDs, err := impactRepo.SegmentIDsByProject(ctx, w.ProjectID)
		if err != nil {
			return err
		}
		if !containsID(segIDs, w.SegmentID) {
			return domain.Conflictf("停气管段不在项目冻结影响范围内")
		}
		conflicts, err := s.findConflicts(ctx, tx, w.SegmentID, w.PlannedStart, w.PlannedEnd, 0)
		if err != nil {
			return err
		}
		if len(conflicts) > 0 {
			return domain.ErrOutageConflict.WithDetails(map[string]interface{}{"conflicts": conflicts})
		}
		if err := repository.NewOutageRepo(tx).Create(ctx, w, s.env.Clock.Now()); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "outage.create", "outage_window", w.ID,
			map[string]interface{}{"segment_id": w.SegmentID})
	})
}

// FindConflictsPublic 供查询层使用的只读冲突检测。
func (s *OutageService) FindConflictsPublic(ctx context.Context, segmentID int64, start, end time.Time, excludeID int64) ([]ConflictInfo, error) {
	return s.findConflicts(ctx, s.env.DB, segmentID, start, end, excludeID)
}

// findConflicts 查询本管段与阀门相邻管段上的重叠活动窗口（排除自身）。
func (s *OutageService) findConflicts(ctx context.Context, q store.Querier, segmentID int64, start, end time.Time, excludeID int64) ([]ConflictInfo, error) {
	valveRepo := repository.NewValveRepo(q)
	adj, err := valveRepo.AdjacentSegmentIDs(ctx, segmentID)
	if err != nil {
		return nil, err
	}
	adjacent := map[int64]bool{}
	segIDs := []int64{segmentID}
	for _, id := range adj {
		adjacent[id] = true
		segIDs = append(segIDs, id)
	}
	wins, err := repository.NewOutageRepo(q).ListOverlapping(ctx, segIDs, start, end, excludeID)
	if err != nil {
		return nil, err
	}
	var out []ConflictInfo
	for _, w := range wins {
		relation := "same_segment"
		if adjacent[w.SegmentID] {
			relation = "adjacent_segment"
		}
		out = append(out, ConflictInfo{
			WindowID:  w.ID,
			ProjectID: w.ProjectID,
			SegmentID: w.SegmentID,
			Status:    string(w.Status),
			Start:     w.PlannedStart.Format(time.RFC3339Nano),
			End:       w.PlannedEnd.Format(time.RFC3339Nano),
			Relation:  relation,
		})
	}
	return out, nil
}

// conflictsFor 针对已有窗口做冲突复查（确认时用）。
func (s *OutageService) conflictsFor(ctx context.Context, tx *sql.Tx, w *domain.OutageWindow) ([]ConflictInfo, error) {
	return s.findConflicts(ctx, tx, w.SegmentID, w.PlannedStart, w.PlannedEnd, w.ID)
}

// Get 查询窗口。
func (s *OutageService) Get(ctx context.Context, id int64) (*domain.OutageWindow, error) {
	return repository.NewOutageRepo(s.env.DB).GetByID(ctx, id)
}

// List 分页查询窗口。
func (s *OutageService) List(ctx context.Context, f repository.OutageFilter, cursor int64, limit int) ([]*domain.OutageWindow, error) {
	return repository.NewOutageRepo(s.env.DB).List(ctx, f, cursor, limit+1)
}

// Confirm 确认停气窗口：与项目保护方案（规则版本）启用校验在同一事务内完成。
// 若项目方案/规则版本未启用，则同事务启用之，保证"停气必带保护"。
func (s *OutageService) Confirm(ctx context.Context, id, version int64, actor string) error {
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		now := s.env.Clock.Now()
		outageRepo := repository.NewOutageRepo(tx)
		w, err := outageRepo.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if w.Version != version {
			return domain.ErrVersionConflict
		}
		if err := domain.EnsureTransit(w.CanTransit(domain.OutageConfirmed), "停气窗口", w.Status, domain.OutageConfirmed); err != nil {
			return err
		}
		// 确认前再查一次冲突（防止确认间隙出现新窗口）
		conflicts, err := s.conflictsFor(ctx, tx, w)
		if err != nil {
			return err
		}
		if len(conflicts) > 0 {
			return domain.ErrOutageConflict.WithDetails(map[string]interface{}{"conflicts": conflicts})
		}
		p, err := repository.NewProjectRepo(tx).GetByID(ctx, w.ProjectID)
		if err != nil {
			return err
		}
		if p.ProtectionPlanID == nil || p.RuleVersionID == nil {
			return domain.Conflictf("项目未绑定保护方案，不能确认停气")
		}
		// 同事务确保保护方案与规则版本处于启用状态
		protectionRepo := repository.NewProtectionRepo(tx)
		plan, err := protectionRepo.GetPlan(ctx, *p.ProtectionPlanID)
		if err != nil {
			return err
		}
		if plan.Status != domain.PlanActive {
			if err := protectionRepo.SetPlanStatus(ctx, plan.ID, domain.PlanActive, now); err != nil {
				return err
			}
		}
		rv, err := protectionRepo.GetRuleVersion(ctx, *p.RuleVersionID)
		if err != nil {
			return err
		}
		if rv.Status != domain.RuleActive {
			if err := protectionRepo.ActivateRuleVersion(ctx, rv.ID, rv.PlanID, now); err != nil {
				return err
			}
		}
		w.ApprovedBy = actor
		if err := outageRepo.UpdateStatus(ctx, w, domain.OutageConfirmed, now); err != nil {
			return err
		}
		if err := s.env.snapshot(ctx, tx, "outage_window", id, &w.ProjectID, "outage.confirm", w); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "outage.confirm", "outage_window", id,
			map[string]interface{}{"plan_id": *p.ProtectionPlanID, "rule_version_id": *p.RuleVersionID})
	})
}

// End 手工结束窗口（active 或 confirmed 逾期未开始的窗口）。
func (s *OutageService) End(ctx context.Context, id, version int64, actor string) error {
	return s.endWindow(ctx, id, version, actor, "outage.end")
}

// Cancel 取消窗口。
func (s *OutageService) Cancel(ctx context.Context, id, version int64, actor string) error {
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		repo := repository.NewOutageRepo(tx)
		w, err := repo.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if w.Version != version {
			return domain.ErrVersionConflict
		}
		if err := domain.EnsureTransit(w.CanTransit(domain.OutageCancelled), "停气窗口", w.Status, domain.OutageCancelled); err != nil {
			return err
		}
		if err := repo.UpdateStatus(ctx, w, domain.OutageCancelled, s.env.Clock.Now()); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "outage.cancel", "outage_window", id, nil)
	})
}

func (s *OutageService) endWindow(ctx context.Context, id, version int64, actor, action string) error {
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		repo := repository.NewOutageRepo(tx)
		w, err := repo.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if w.Version != version {
			return domain.ErrVersionConflict
		}
		if err := domain.EnsureTransit(w.CanTransit(domain.OutageEnded), "停气窗口", w.Status, domain.OutageEnded); err != nil {
			return err
		}
		now := s.env.Clock.Now()
		w.ActualEnd = &now
		if w.ActualStart == nil && w.Status == domain.OutageActive {
			w.ActualStart = &now
		}
		if err := repo.UpdateStatus(ctx, w, domain.OutageEnded, now); err != nil {
			return err
		}
		if err := s.env.snapshot(ctx, tx, "outage_window", id, &w.ProjectID, action, w); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, action, "outage_window", id, nil)
	})
}

func containsID(ids []int64, id int64) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}
