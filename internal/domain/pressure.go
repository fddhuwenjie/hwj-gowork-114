package domain

import "time"

// PressureTest 为试压记录。
type PressureTest struct {
	ID              int64              `json:"id"`
	ProjectID       int64              `json:"project_id"`
	SegmentIDs      []int64            `json:"segment_ids"`
	TestPressureMPa float64            `json:"test_pressure_mpa"`
	DurationMin     int                `json:"duration_min"`
	Medium          string             `json:"medium"`
	Result          string             `json:"result"` // pass / fail
	TestedBy        string             `json:"tested_by"`
	TestedAt        time.Time          `json:"tested_at"`
	Status          PressureTestStatus `json:"status"`
	ReviewedBy      string             `json:"reviewed_by,omitempty"`
	ReviewedAt      *time.Time         `json:"reviewed_at,omitempty"`
	ReviewNote      string             `json:"review_note,omitempty"`
	Version         int64              `json:"version"`
	CreatedAt       time.Time          `json:"created_at"`
	UpdatedAt       time.Time          `json:"updated_at"`
}

// Validate 校验试压记录。
func (t *PressureTest) Validate() error {
	if t.ProjectID <= 0 {
		return Validationf("试压记录必须挂接施工项目")
	}
	if len(t.SegmentIDs) == 0 {
		return Validationf("试压必须覆盖至少一个管段")
	}
	seen := map[int64]bool{}
	for _, id := range t.SegmentIDs {
		if id <= 0 {
			return Validationf("试压管段 id 非法")
		}
		if seen[id] {
			return Validationf("试压管段存在重复")
		}
		seen[id] = true
	}
	if t.TestPressureMPa <= 0 {
		return Validationf("试验压力必须为正数")
	}
	if t.DurationMin <= 0 {
		return Validationf("试压时长必须为正数")
	}
	if t.Result != "pass" && t.Result != "fail" {
		return Validationf("试压结果必须为 pass 或 fail")
	}
	if t.TestedBy == "" || t.TestedAt.IsZero() {
		return Validationf("试压人与试压时间必填")
	}
	return nil
}

// CoversAll 判断本记录覆盖的管段集合是否覆盖 required 中的全部管段。
func (t *PressureTest) CoversAll(required []int64) bool {
	set := map[int64]bool{}
	for _, id := range t.SegmentIDs {
		set[id] = true
	}
	for _, id := range required {
		if !set[id] {
			return false
		}
	}
	return true
}
