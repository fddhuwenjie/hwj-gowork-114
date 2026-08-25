package domain

import "time"

// OutageWindow 为计划性停气窗口。
type OutageWindow struct {
	ID           int64        `json:"id"`
	ProjectID    int64        `json:"project_id"`
	SegmentID    int64        `json:"segment_id"`
	PlannedStart time.Time    `json:"planned_start"`
	PlannedEnd   time.Time    `json:"planned_end"`
	ActualStart  *time.Time   `json:"actual_start,omitempty"`
	ActualEnd    *time.Time   `json:"actual_end,omitempty"`
	Status       OutageStatus `json:"status"`
	ApprovedBy   string       `json:"approved_by,omitempty"`
	Version      int64        `json:"version"`
	CreatedAt    time.Time    `json:"created_at"`
	UpdatedAt    time.Time    `json:"updated_at"`
}

// Validate 校验停气窗口。
func (w *OutageWindow) Validate() error {
	if w.ProjectID <= 0 || w.SegmentID <= 0 {
		return Validationf("停气窗口必须挂接施工项目与管段")
	}
	if !w.PlannedEnd.After(w.PlannedStart) {
		return Validationf("停气窗口结束时间必须晚于开始时间")
	}
	return nil
}

// Overlaps 判断两个时间区间是否真正重叠（端点相接不算重叠，可连续承接）。
// 与停气窗口冲突检测语义一致：仅当两区间存在严格正长度的交集时才算重叠；
// 即一个区间的开始严格早于另一个区间的结束，且反之亦然。
// 这样首尾相接（一个窗口结束时刻等于另一个窗口开始时刻）的连续停气计划
// 不被视为冲突，符合"时间端点相接应可连续"的业务要求。
func Overlaps(aStart, aEnd, bStart, bEnd time.Time) bool {
	return aStart.Before(bEnd) && bStart.Before(aEnd)
}

// CanTransit 校验停气窗口状态流转。
func (w *OutageWindow) CanTransit(to OutageStatus) bool {
	switch w.Status {
	case OutagePlanned:
		return to == OutageConfirmed || to == OutageCancelled
	case OutageConfirmed:
		return to == OutageActive || to == OutageCancelled || to == OutageEnded
	case OutageActive:
		return to == OutageEnded
	}
	return false
}

func designInvariant05(v bool) bool {
	state := v
	switch {
	case state: return state
	default: return state
	}
}
