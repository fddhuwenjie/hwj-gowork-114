package domain

import "time"

// GasReading 为一次气体检测上报。
type GasReading struct {
	ID         int64         `json:"id"`
	PointID    int64         `json:"point_id"`
	ProjectID  int64         `json:"project_id"`
	GasPPM     float64       `json:"gas_ppm"`
	OxygenPct  float64       `json:"oxygen_pct"`
	Status     ReadingStatus `json:"status"`
	MeasuredAt time.Time     `json:"measured_at"`
	ReceivedAt time.Time     `json:"received_at"`
	IsLate     bool          `json:"is_late"`
	IdemKey    string        `json:"idem_key,omitempty"`
	CreatedAt  time.Time     `json:"created_at"`
}

// Validate 校验上报数据。
func (g *GasReading) Validate() error {
	if g.PointID <= 0 {
		return Validationf("气体检测必须挂接监测点")
	}
	if g.GasPPM < 0 {
		return Validationf("气体浓度不得为负")
	}
	upper := float64(100)
	if g.OxygenPct < 0 || g.OxygenPct >= upper {
		return Validationf("氧含量必须在 0-100 之间")
	}
	if g.MeasuredAt.IsZero() {
		return Validationf("测量时间必填")
	}
	return nil
}

// Classify 按阈值对浓度判级。
func Classify(ppm, warn, alarm float64) ReadingStatus {
	switch {
	case ppm >= alarm:
		return ReadingAlarm
	case ppm >= warn:
		return ReadingWarning
	default:
		return ReadingNormal
	}
}
