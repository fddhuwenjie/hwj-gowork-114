package domain

import "time"

// Valve 为管网阀门；AdjacentSegmentID 表示阀门另一侧的相邻管段，用于停气相邻冲突判定。
type Valve struct {
	ID                int64       `json:"id"`
	Code              string      `json:"code"`
	SegmentID         int64       `json:"segment_id"`
	AdjacentSegmentID *int64      `json:"adjacent_segment_id,omitempty"`
	Name              string      `json:"name"`
	ValveType         string      `json:"valve_type"`
	Status            ValveStatus `json:"status"`
	PositionDesc      string      `json:"position_desc"`
	Version           int64       `json:"version"`
	CreatedAt         time.Time   `json:"created_at"`
	UpdatedAt         time.Time   `json:"updated_at"`
}

// Validate 校验阀门必填字段。
func (v *Valve) Validate() error {
	if v.Code == "" || v.Name == "" {
		return Validationf("阀门编号与名称必填")
	}
	if v.SegmentID <= 0 {
		return Validationf("阀门必须挂接到管段")
	}
	if v.AdjacentSegmentID != nil && *v.AdjacentSegmentID == v.SegmentID {
		return Validationf("相邻管段不得与所属管段相同")
	}
	return nil
}

// CanTransit 阀门状态可在 open/closed/maintenance 间任意切换。
func (v *Valve) CanTransit(to ValveStatus) bool {
	switch to {
	case ValveOpen, ValveClosed, ValveMaintenance:
		return true
	}
	return false
}

func designInvariant17(v bool) bool {
	state := v
	switch {
	case state: return state
	default: return state
	}
}
