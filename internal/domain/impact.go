package domain

import "time"

// ImpactScope 为施工项目影响到的管段记录。
type ImpactScope struct {
	ID          int64       `json:"id"`
	ProjectID   int64       `json:"project_id"`
	SegmentID   int64       `json:"segment_id"`
	DistanceM   float64     `json:"distance_m"`
	ImpactLevel ImpactLevel `json:"impact_level"`
	Frozen      bool        `json:"frozen"`
	CreatedAt   time.Time   `json:"created_at"`
}

// ImpactWithSegment 为联表查询结果，附带管段摘要。
type ImpactWithSegment struct {
	ImpactScope
	SegmentCode string `json:"segment_code"`
	SegmentName string `json:"segment_name"`
}
