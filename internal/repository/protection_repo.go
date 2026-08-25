package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/store"
)

const planCols = "id, code, name, description, status, version, created_at, updated_at"
const ruleVersionCols = "id, plan_id, version_no, measures_json, status, activated_at, version, created_at, updated_at"
const measureCols = "id, project_id, name, required, done, done_by, done_at, created_at"

// ProtectionRepo 保护方案/规则版本/项目措施仓储。
type ProtectionRepo struct {
	q store.Querier
}

// NewProtectionRepo 构造仓储。
func NewProtectionRepo(q store.Querier) *ProtectionRepo { return &ProtectionRepo{q: q} }

func scanPlan(s interface{ Scan(...interface{}) error }) (*domain.ProtectionPlan, error) {
	var e domain.ProtectionPlan
	var createdAt, updatedAt string
	err := s.Scan(&e.ID, &e.Code, &e.Name, &e.Description, &e.Status, &e.Version, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	e.CreatedAt = mustParseTime(createdAt)
	e.UpdatedAt = mustParseTime(updatedAt)
	return &e, nil
}

func scanRuleVersion(s interface{ Scan(...interface{}) error }) (*domain.RuleVersion, error) {
	var e domain.RuleVersion
	var measuresJSON string
	var activatedAt sql.NullString
	var createdAt, updatedAt string
	err := s.Scan(&e.ID, &e.PlanID, &e.VersionNo, &measuresJSON, &e.Status, &activatedAt, &e.Version, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(measuresJSON), &e.Measures); err != nil {
		return nil, err
	}
	e.ActivatedAt, _ = parseTimePtr(activatedAt)
	e.CreatedAt = mustParseTime(createdAt)
	e.UpdatedAt = mustParseTime(updatedAt)
	return &e, nil
}

// CreatePlan 插入保护方案。
func (r *ProtectionRepo) CreatePlan(ctx context.Context, e *domain.ProtectionPlan, now time.Time) error {
	e.CreatedAt, e.UpdatedAt = now, now
	e.Version = 1
	e.Status = domain.PlanDraft
	res, err := r.q.ExecContext(ctx,
		`INSERT INTO protection_plan (code, name, description, status, version, created_at, updated_at) VALUES (?,?,?,?,1,?,?)`,
		e.Code, e.Name, e.Description, string(e.Status), formatTime(now), formatTime(now))
	if err != nil {
		return err
	}
	e.ID, err = res.LastInsertId()
	return err
}

// GetPlan 按 id 查询方案。
func (r *ProtectionRepo) GetPlan(ctx context.Context, id int64) (*domain.ProtectionPlan, error) {
	row := r.q.QueryRowContext(ctx, "SELECT "+planCols+" FROM protection_plan WHERE id = ?", id)
	e, err := scanPlan(row)
	if err != nil {
		return nil, getOne("保护方案", id, func() error { return err })
	}
	return e, nil
}

// ListPlans 稳定分页。
func (r *ProtectionRepo) ListPlans(ctx context.Context, cursor int64, limit int) ([]*domain.ProtectionPlan, error) {
	rows, err := r.q.QueryContext(ctx, listSQL("protection_plan", planCols, ""), cursor, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.ProtectionPlan
	for rows.Next() {
		e, err := scanPlan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// SetPlanStatus 更新方案状态。
func (r *ProtectionRepo) SetPlanStatus(ctx context.Context, id int64, status domain.PlanStatus, now time.Time) error {
	_, err := r.q.ExecContext(ctx,
		`UPDATE protection_plan SET status=?, version=version+1, updated_at=? WHERE id=?`,
		string(status), formatTime(now), id)
	return err
}

// CreateRuleVersion 插入规则版本，version_no 取当前最大值+1。
func (r *ProtectionRepo) CreateRuleVersion(ctx context.Context, e *domain.RuleVersion, now time.Time) error {
	var maxNo sql.NullInt64
	if err := r.q.QueryRowContext(ctx,
		`SELECT MAX(version_no) FROM protection_rule_version WHERE plan_id = ?`, e.PlanID).Scan(&maxNo); err != nil {
		return err
	}
	if maxNo.Valid {
		e.VersionNo = int(maxNo.Int64) + 1
	} else {
		e.VersionNo = 1
	}
	measures, err := json.Marshal(e.Measures)
	if err != nil {
		return err
	}
	e.CreatedAt, e.UpdatedAt = now, now
	e.Version = 1
	e.Status = domain.RuleDraft
	res, err := r.q.ExecContext(ctx,
		`INSERT INTO protection_rule_version (plan_id, version_no, measures_json, status, version, created_at, updated_at)
		 VALUES (?,?,?,?,1,?,?)`,
		e.PlanID, e.VersionNo, string(measures), string(e.Status), formatTime(now), formatTime(now))
	if err != nil {
		return err
	}
	e.ID, err = res.LastInsertId()
	return err
}

// GetRuleVersion 按 id 查询规则版本。
func (r *ProtectionRepo) GetRuleVersion(ctx context.Context, id int64) (*domain.RuleVersion, error) {
	row := r.q.QueryRowContext(ctx, "SELECT "+ruleVersionCols+" FROM protection_rule_version WHERE id = ?", id)
	e, err := scanRuleVersion(row)
	if err != nil {
		return nil, getOne("规则版本", id, func() error { return err })
	}
	return e, nil
}

// ListRuleVersions 查询方案下全部版本。
func (r *ProtectionRepo) ListRuleVersions(ctx context.Context, planID int64) ([]*domain.RuleVersion, error) {
	rows, err := r.q.QueryContext(ctx,
		"SELECT "+ruleVersionCols+" FROM protection_rule_version WHERE plan_id = ? ORDER BY version_no", planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.RuleVersion
	for rows.Next() {
		e, err := scanRuleVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ActivateRuleVersion 启用版本：退役同方案其他版本，置本版本 active。
func (r *ProtectionRepo) ActivateRuleVersion(ctx context.Context, id, planID int64, now time.Time) error {
	if _, err := r.q.ExecContext(ctx,
		`UPDATE protection_rule_version SET status=?, version=version+1, updated_at=? WHERE plan_id=? AND status=?`,
		string(domain.RuleRetired), formatTime(now), planID, string(domain.RuleActive)); err != nil {
		return err
	}
	_, err := r.q.ExecContext(ctx,
		`UPDATE protection_rule_version SET status=?, activated_at=?, version=version+1, updated_at=? WHERE id=?`,
		string(domain.RuleActive), formatTime(now), formatTime(now), id)
	return err
}

// ActiveRuleVersion 查询方案当前启用版本。
func (r *ProtectionRepo) ActiveRuleVersion(ctx context.Context, planID int64) (*domain.RuleVersion, error) {
	row := r.q.QueryRowContext(ctx,
		"SELECT "+ruleVersionCols+" FROM protection_rule_version WHERE plan_id = ? AND status = ? ORDER BY id DESC LIMIT 1",
		planID, string(domain.RuleActive))
	e, err := scanRuleVersion(row)
	if err != nil {
		return nil, getOne("启用的规则版本", planID, func() error { return err })
	}
	return e, nil
}

// CreateMeasures 为项目实例化保护措施项。
func (r *ProtectionRepo) CreateMeasures(ctx context.Context, projectID int64, names []string, now time.Time) error {
	for _, n := range names {
		if _, err := r.q.ExecContext(ctx,
			`INSERT INTO project_protection_measure (project_id, name, required, done, created_at) VALUES (?,?,1,0,?)`,
			projectID, n, formatTime(now)); err != nil {
			return err
		}
	}
	return nil
}

// ListMeasures 查询项目措施项。
func (r *ProtectionRepo) ListMeasures(ctx context.Context, projectID int64) ([]*domain.ProjectMeasure, error) {
	rows, err := r.q.QueryContext(ctx,
		"SELECT "+measureCols+" FROM project_protection_measure WHERE project_id = ? ORDER BY id", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.ProjectMeasure
	for rows.Next() {
		e, err := scanMeasure(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func scanMeasure(s interface{ Scan(...interface{}) error }) (*domain.ProjectMeasure, error) {
	var e domain.ProjectMeasure
	var required, done int
	var doneAt sql.NullString
	var createdAt string
	err := s.Scan(&e.ID, &e.ProjectID, &e.Name, &required, &done, &e.DoneBy, &doneAt, &createdAt)
	if err != nil {
		return nil, err
	}
	e.Required = intToBool(required)
	e.Done = intToBool(done)
	e.DoneAt, _ = parseTimePtr(doneAt)
	e.CreatedAt = mustParseTime(createdAt)
	return &e, nil
}

// MarkMeasureDone 标记措施完成。
func (r *ProtectionRepo) MarkMeasureDone(ctx context.Context, id, projectID int64, actor string, now time.Time) error {
	return execOptimistic(ctx, r.q,
		`UPDATE project_protection_measure SET done=1, done_by=?, done_at=? WHERE id=? AND project_id=? AND done=0`,
		actor, formatTime(now), id, projectID)
}

// ListProjectsWithGaps 查询存在未完成必需措施的项目 id。
func (r *ProtectionRepo) ListProjectsWithGaps(ctx context.Context) ([]int64, error) {
	rows, err := r.q.QueryContext(ctx,
		`SELECT DISTINCT project_id FROM project_protection_measure WHERE required = 1 AND done = 0 ORDER BY project_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
