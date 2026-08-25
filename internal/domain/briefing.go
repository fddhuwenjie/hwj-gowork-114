package domain

import "time"

// SiteBriefing 为现场交底记录。
type SiteBriefing struct {
	ID             int64          `json:"id"`
	ProjectID      int64          `json:"project_id"`
	BriefedBy      string         `json:"briefed_by"`
	Content        string         `json:"content"`
	Status         BriefingStatus `json:"status"`
	ConfirmedBy    string         `json:"confirmed_by,omitempty"`
	ConfirmIdemKey string         `json:"confirm_idem_key,omitempty"`
	ConfirmedAt    *time.Time     `json:"confirmed_at,omitempty"`
	CreatedAt      time.Time      `json:"created_at"`
}

// Validate 校验交底记录。
func (b *SiteBriefing) Validate() error {
	if b.ProjectID <= 0 {
		return Validationf("交底必须挂接施工项目")
	}
	if b.BriefedBy == "" || b.Content == "" {
		return Validationf("交底人与交底内容必填")
	}
	return nil
}
