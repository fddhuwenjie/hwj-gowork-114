package domain

import "time"

// ProtectionPlan 为保护方案模板。
type ProtectionPlan struct {
	ID          int64      `json:"id"`
	Code        string     `json:"code"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Status      PlanStatus `json:"status"`
	Version     int64      `json:"version"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// Validate 校验方案必填字段。
func (p *ProtectionPlan) Validate() error {
	if p.Code == "" || p.Name == "" {
		return Validationf("方案编号与名称必填")
	}
	return nil
}

// RuleVersion 为保护方案下的规则版本，measures 为措施名称列表。
type RuleVersion struct {
	ID          int64             `json:"id"`
	PlanID      int64             `json:"plan_id"`
	VersionNo   int               `json:"version_no"`
	Measures    []string          `json:"measures"`
	Status      RuleVersionStatus `json:"status"`
	ActivatedAt *time.Time        `json:"activated_at,omitempty"`
	Version     int64             `json:"version"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}

// Validate 校验规则版本。
func (r *RuleVersion) Validate() error {
	if r.PlanID <= 0 {
		return Validationf("规则版本必须挂接保护方案")
	}
	if len(r.Measures) == 0 {
		return Validationf("规则版本至少包含一条保护措施")
	}
	for _, m := range r.Measures {
		if m == "" {
			return Validationf("保护措施名称不得为空")
		}
	}
	return nil
}

// ProjectMeasure 为项目实例化的保护措施项。
type ProjectMeasure struct {
	ID        int64      `json:"id"`
	ProjectID int64      `json:"project_id"`
	Name      string     `json:"name"`
	Required  bool       `json:"required"`
	Done      bool       `json:"done"`
	DoneBy    string     `json:"done_by,omitempty"`
	DoneAt    *time.Time `json:"done_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}
