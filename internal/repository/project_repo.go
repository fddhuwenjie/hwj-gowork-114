package repository

import (
	"context"
	"database/sql"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/store"
)

const projectCols = "id, code, name, contractor, address, lng, lat, radius_m, risk_level, status, start_at, end_at, protection_plan_id, rule_version_id, impact_frozen, due_notified, valve_reset_by, valve_reset_at, version, created_at, updated_at"

// ProjectRepo 施工项目仓储。
type ProjectRepo struct {
	q store.Querier
}

// NewProjectRepo 构造仓储。
func NewProjectRepo(q store.Querier) *ProjectRepo { return &ProjectRepo{q: q} }

func scanProject(s interface{ Scan(...interface{}) error }) (*domain.Project, error) {
	var e domain.Project
	var startAt, endAt, createdAt, updatedAt string
	var planID, ruleVersionID sql.NullInt64
	var frozen, notified int
	var valveResetAt sql.NullString
	err := s.Scan(&e.ID, &e.Code, &e.Name, &e.Contractor, &e.Address, &e.Lng, &e.Lat,
		&e.RadiusM, &e.RiskLevel, &e.Status, &startAt, &endAt, &planID, &ruleVersionID,
		&frozen, &notified, &e.ValveResetBy, &valveResetAt, &e.Version, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	e.StartAt = mustParseTime(startAt)
	e.EndAt = mustParseTime(endAt)
	e.CreatedAt = mustParseTime(createdAt)
	e.UpdatedAt = mustParseTime(updatedAt)
	if planID.Valid {
		e.ProtectionPlanID = &planID.Int64
	}
	if ruleVersionID.Valid {
		e.RuleVersionID = &ruleVersionID.Int64
	}
	e.ImpactFrozen = intToBool(frozen)
	e.DueNotified = intToBool(notified)
	e.ValveResetAt, _ = parseTimePtr(valveResetAt)
	return &e, nil
}

// Create 插入项目草稿。
func (r *ProjectRepo) Create(ctx context.Context, e *domain.Project, now time.Time) error {
	e.CreatedAt, e.UpdatedAt = now, now
	e.Version = 1
	e.Status = domain.ProjectDraft
	res, err := r.q.ExecContext(ctx,
		`INSERT INTO construction_project (code, name, contractor, address, lng, lat, radius_m, risk_level, status, start_at, end_at, version, created_at, updated_at)
		 VALUES (?,?,?,?,?,?,?,?,?,?,?,1,?,?)`,
		e.Code, e.Name, e.Contractor, e.Address, e.Lng, e.Lat, e.RadiusM, string(e.RiskLevel),
		string(e.Status), formatTime(e.StartAt), formatTime(e.EndAt),
		formatTime(now), formatTime(now))
	if err != nil {
		return err
	}
	e.ID, err = res.LastInsertId()
	return err
}

// GetByID 按 id 查询。
func (r *ProjectRepo) GetByID(ctx context.Context, id int64) (*domain.Project, error) {
	row := r.q.QueryRowContext(ctx, "SELECT "+projectCols+" FROM construction_project WHERE id = ?", id)
	e, err := scanProject(row)
	if err != nil {
		return nil, getOne("施工项目", id, func() error { return err })
	}
	return e, nil
}

// UpdateStatus 乐观锁流转状态。
func (r *ProjectRepo) UpdateStatus(ctx context.Context, id, version int64, to domain.ProjectStatus, now time.Time) error {
	return execOptimistic(ctx, r.q,
		`UPDATE construction_project SET status=?, version=version+1, updated_at=? WHERE id=? AND version=?`,
		string(to), formatTime(now), id, version)
}

// Freeze 审批冻结：写入方案/规则版本/风险等级并置冻结标志。
func (r *ProjectRepo) Freeze(ctx context.Context, id, version, planID, ruleVersionID int64, risk domain.RiskLevel, now time.Time) error {
	return execOptimistic(ctx, r.q,
		`UPDATE construction_project SET status=?, protection_plan_id=?, rule_version_id=?, risk_level=?, impact_frozen=1, version=version+1, updated_at=?
		 WHERE id=? AND version=?`,
		string(domain.ProjectApproved), planID, ruleVersionID, string(risk), formatTime(now), id, version)
}

// MarkDueNotified 标记临期提醒已发送。
func (r *ProjectRepo) MarkDueNotified(ctx context.Context, id int64, now time.Time) error {
	_, err := r.q.ExecContext(ctx,
		`UPDATE construction_project SET due_notified=1, updated_at=? WHERE id=?`, formatTime(now), id)
	return err
}

// MarkValveReset 登记阀门复位。
func (r *ProjectRepo) MarkValveReset(ctx context.Context, id, version int64, actor string, now time.Time) error {
	return execOptimistic(ctx, r.q,
		`UPDATE construction_project SET valve_reset_by=?, valve_reset_at=?, version=version+1, updated_at=? WHERE id=? AND version=?`,
		actor, formatTime(now), formatTime(now), id, version)
}

// ProjectFilter 列表过滤。
type ProjectFilter struct {
	Status string
}

// List 稳定分页。
func (r *ProjectRepo) List(ctx context.Context, f ProjectFilter, cursor int64, limit int) ([]*domain.Project, error) {
	where := ""
	args := []interface{}{}
	if f.Status != "" {
		where = appendCond(where, "status = ?")
		args = append(args, f.Status)
	}
	args = append(args, cursor, limit)
	rows, err := r.q.QueryContext(ctx, listSQL("construction_project", projectCols, where), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Project
	for rows.Next() {
		e, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListActive 查询处于施工全过程状态（需要监测有效）的项目。
func (r *ProjectRepo) ListActive(ctx context.Context) ([]*domain.Project, error) {
	statuses := domain.ActiveProjectStatuses()
	where := "status IN (" + placeholders(len(statuses)) + ")"
	args := make([]interface{}, 0, len(statuses))
	for _, s := range statuses {
		args = append(args, string(s))
	}
	rows, err := r.q.QueryContext(ctx,
		"SELECT "+projectCols+" FROM construction_project WHERE "+where+" ORDER BY id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Project
	for rows.Next() {
		e, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
