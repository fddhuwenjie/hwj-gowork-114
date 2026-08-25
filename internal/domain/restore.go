package domain

import "time"

// RestorePermit 为恢复供气许可。
type RestorePermit struct {
	ID            int64         `json:"id"`
	ProjectID     int64         `json:"project_id"`
	Applicant     string        `json:"applicant"`
	Reviewer      string        `json:"reviewer,omitempty"`
	Status        PermitStatus  `json:"status"`
	Preconditions []PrecondItem `json:"preconditions,omitempty"`
	ReviewNote    string        `json:"review_note,omitempty"`
	ReviewedAt    *time.Time    `json:"reviewed_at,omitempty"`
	IssuedBy      string        `json:"issued_by,omitempty"`
	IssuedAt      *time.Time    `json:"issued_at,omitempty"`
	Version       int64         `json:"version"`
	CreatedAt     time.Time     `json:"created_at"`
	UpdatedAt     time.Time     `json:"updated_at"`
}

// PrecondItem 为复气前置条件单项检查结果。
type PrecondItem struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Pass   bool   `json:"pass"`
	Detail string `json:"detail,omitempty"`
}

// Validate 校验许可申请。
func (p *RestorePermit) Validate() error {
	if p.ProjectID <= 0 {
		return Validationf("复气许可必须挂接施工项目")
	}
	if p.Applicant == "" {
		return Validationf("复气申请人必填")
	}
	return nil
}
