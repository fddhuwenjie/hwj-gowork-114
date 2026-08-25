package domain

import "time"

// Archive 为地下管线档案。
type Archive struct {
	ID           int64     `json:"id"`
	ArchiveNo    string    `json:"archive_no"`
	SegmentID    int64     `json:"segment_id"`
	SurveyDate   string    `json:"survey_date"`
	DrawingRef   string    `json:"drawing_ref"`
	DepthProfile string    `json:"depth_profile"`
	Notes        string    `json:"notes"`
	CreatedBy    string    `json:"created_by"`
	Version      int64     `json:"version"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Validate 校验档案必填字段。
func (a *Archive) Validate() error {
	if a.ArchiveNo == "" {
		return Validationf("档案编号必填")
	}
	if a.SegmentID <= 0 {
		return Validationf("档案必须挂接到管段")
	}
	if a.SurveyDate == "" {
		return Validationf("测绘日期必填")
	}
	return nil
}
