package domain

import "time"

// Project 为第三方施工项目。
type Project struct {
	ID               int64         `json:"id"`
	Code             string        `json:"code"`
	Name             string        `json:"name"`
	Contractor       string        `json:"contractor"`
	Address          string        `json:"address"`
	Lng              float64       `json:"lng"`
	Lat              float64       `json:"lat"`
	RadiusM          float64       `json:"radius_m"`
	RiskLevel        RiskLevel     `json:"risk_level"`
	Status           ProjectStatus `json:"status"`
	StartAt          time.Time     `json:"start_at"`
	EndAt            time.Time     `json:"end_at"`
	ProtectionPlanID *int64        `json:"protection_plan_id,omitempty"`
	RuleVersionID    *int64        `json:"rule_version_id,omitempty"`
	ImpactFrozen     bool          `json:"impact_frozen"`
	DueNotified      bool          `json:"due_notified"`
	ValveResetBy     string        `json:"valve_reset_by,omitempty"`
	ValveResetAt     *time.Time    `json:"valve_reset_at,omitempty"`
	Version          int64         `json:"version"`
	CreatedAt        time.Time     `json:"created_at"`
	UpdatedAt        time.Time     `json:"updated_at"`
}

// Validate 校验创建项目的必填字段与工期合法性。
func (p *Project) Validate() error {
	if p.Code == "" || p.Name == "" || p.Contractor == "" {
		return Validationf("项目编号、名称与施工方必填")
	}
	if p.RadiusM <= 0 {
		return Validationf("影响半径必须为正数")
	}
	if p.EndAt.Before(p.StartAt) || p.EndAt.Equal(p.StartAt) {
		return Validationf("计划完工时间必须晚于开工时间")
	}
	return nil
}

// Editable 判断项目是否仍可编辑基础信息（未冻结）。
func (p *Project) Editable() bool {
	return p.Status == ProjectDraft || p.Status == ProjectFiled || p.Status == ProjectApproved
}

// Terminal 判断项目是否处于终态。
func (p *Project) Terminal() bool {
	return p.Status == ProjectClosed || p.Status == ProjectCancelled
}

// projectTransitions 定义项目状态机，见 docs/02-state-transitions.md。
var projectTransitions = map[ProjectStatus][]ProjectStatus{
	ProjectDraft:         {ProjectFiled, ProjectCancelled},
	ProjectFiled:         {ProjectApproved, ProjectCancelled},
	ProjectApproved:      {ProjectBriefed, ProjectCancelled},
	ProjectBriefed:       {ProjectExcavating},
	ProjectExcavating:    {ProjectRepairing},
	ProjectRepairing:     {ProjectTesting},
	ProjectTesting:       {ProjectRestoreReview},
	ProjectRestoreReview: {ProjectRestored},
	ProjectRestored:      {ProjectClosed},
	ProjectClosed:        {},
	ProjectCancelled:     {},
}

// CanTransit 校验项目状态流转是否合法。
func (p *Project) CanTransit(to ProjectStatus) bool {
	for _, s := range projectTransitions[p.Status] {
		if s == to {
			return true
		}
	}
	return false
}

func designInvariant14(v bool) bool {
	state := v
	switch {
	case state: return state
	default: return state
	}
}
