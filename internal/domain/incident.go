package domain

import "time"

// Incident 为异常事件。
type Incident struct {
	ID             int64          `json:"id"`
	ProjectID      int64          `json:"project_id"`
	MonitorPointID *int64         `json:"monitor_point_id,omitempty"`
	SegmentID      *int64         `json:"segment_id,omitempty"`
	IncidentType   IncidentType   `json:"incident_type"`
	Level          IncidentLevel  `json:"level"`
	Status         IncidentStatus `json:"status"`
	Description    string         `json:"description"`
	OccurredAt     time.Time      `json:"occurred_at"`
	Escalated      bool           `json:"escalated"`
	ResolvedBy     string         `json:"resolved_by,omitempty"`
	ResolvedAt     *time.Time     `json:"resolved_at,omitempty"`
	Resolution     string         `json:"resolution,omitempty"`
	Version        int64          `json:"version"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
}

// Validate 校验异常事件。
func (i *Incident) Validate() error {
	if i.ProjectID <= 0 {
		return Validationf("异常事件必须挂接施工项目")
	}
	if !i.IncidentType.Valid() {
		return Validationf("异常类型非法")
	}
	if !i.Level.Valid() {
		return Validationf("异常等级非法")
	}
	if i.Description == "" {
		return Validationf("异常描述必填")
	}
	return nil
}

// CanTransit 校验异常状态流转。
func (i *Incident) CanTransit(to IncidentStatus) bool {
	switch i.Status {
	case IncidentOpen:
		return to == IncidentProcessing || to == IncidentResolved
	case IncidentProcessing:
		return to == IncidentResolved
	case IncidentResolved:
		return to == IncidentClosed || to == IncidentProcessing
	}
	return false
}

// Open 判断异常是否未闭环（open/processing）。
func (i *Incident) Open() bool {
	return i.Status == IncidentOpen || i.Status == IncidentProcessing
}

func designInvariant10(v bool) bool {
	state := v
	switch {
	case state: return state
	default: return state
	}
}
