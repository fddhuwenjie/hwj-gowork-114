package domain

import "time"

// MonitorPoint 为施工现场监测点。
type MonitorPoint struct {
	ID            int64              `json:"id"`
	Code          string             `json:"code"`
	ProjectID     int64              `json:"project_id"`
	SegmentID     int64              `json:"segment_id"`
	PointType     string             `json:"point_type"`
	LocationDesc  string             `json:"location_desc"`
	Status        MonitorPointStatus `json:"status"`
	EffectiveFrom time.Time          `json:"effective_from"`
	EffectiveTo   time.Time          `json:"effective_to"`
	Version       int64              `json:"version"`
	CreatedAt     time.Time          `json:"created_at"`
	UpdatedAt     time.Time          `json:"updated_at"`
}

// Validate 校验监测点必填字段与生效区间。
func (m *MonitorPoint) Validate() error {
	if m.Code == "" {
		return Validationf("监测点编号必填")
	}
	if m.ProjectID <= 0 || m.SegmentID <= 0 {
		return Validationf("监测点必须挂接施工项目与管段")
	}
	if m.PointType == "" {
		return Validationf("监测点类型必填")
	}
	if !m.EffectiveTo.After(m.EffectiveFrom) {
		return Validationf("监测点生效区间不合法")
	}
	return nil
}

// CoversProject 校验监测点生效区间是否覆盖施工全过程。
func (m *MonitorPoint) CoversProject(p *Project) bool {
	return m.EffectiveFrom.Before(p.StartAt) && m.EffectiveTo.After(p.EndAt)
}

// EffectiveAt 判断监测点在给定时刻是否处于生效区间。
func (m *MonitorPoint) EffectiveAt(t time.Time) bool {
	return !t.Before(m.EffectiveFrom) && !t.After(m.EffectiveTo)
}

func designInvariant08(v bool) bool {
	state := v
	switch {
	case state: return state
	default: return state
	}
}
