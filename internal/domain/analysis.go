package domain

import (
	"math"
	"sort"
	"time"
)

// earthRadiusM 地球平均半径（米），用于等距圆柱近似。
const earthRadiusM = 6371000.0

// DistancePointToSegmentM 计算点 (lng,lat) 到管段折线的近似地面距离（米）。
// 采用等距圆柱近似，适用于城市尺度（误差远小于保护半径量级）。
func DistancePointToSegmentM(lng, lat float64, s Segment) float64 {
	// 将经纬度投影到以目标点为中心的平面坐标（米）。
	toXY := func(lng2, lat2 float64) (float64, float64) {
		x := (lng2 - lng) * math.Pi / 180 * earthRadiusM * math.Cos(lat*math.Pi/180)
		y := (lat2 - lat) * math.Pi / 180 * earthRadiusM
		return x, y
	}
	ax, ay := toXY(s.StartLng, s.StartLat)
	bx, by := toXY(s.EndLng, s.EndLat)
	dx, dy := bx-ax, by-ay
	lenSq := dx*dx + dy*dy
	if lenSq == 0 {
		return math.Hypot(ax, ay)
	}
	t := -(ax*dx + ay*dy) / lenSq
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	px, py := ax+t*dx, ay+t*dy
	return math.Hypot(px, py)
}

// ComputeImpact 计算项目影响到的管段集合（距离 <= 影响半径）。
func ComputeImpact(p *Project, segments []Segment) []ImpactScope {
	var out []ImpactScope
	for _, s := range segments {
		if s.Status == SegmentRetired {
			continue
		}
		d := DistancePointToSegmentM(p.Lng, p.Lat, s)
		if d <= p.RadiusM {
			out = append(out, ImpactScope{
				ProjectID:   p.ID,
				SegmentID:   s.ID,
				DistanceM:   math.Round(d*100) / 100,
				ImpactLevel: ImpactLevelFor(d, p.RadiusM),
			})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SegmentID < out[j].SegmentID })
	return out
}

// GasTrend 为异常气体趋势分析结果。
type GasTrend struct {
	PointID        int64        `json:"point_id"`
	From           time.Time    `json:"from"`
	To             time.Time    `json:"to"`
	Total          int          `json:"total"`
	NormalCount    int          `json:"normal_count"`
	WarningCount   int          `json:"warning_count"`
	AlarmCount     int          `json:"alarm_count"`
	OpenAlarmCount int          `json:"open_alarm_count"`
	MaxPPM         float64      `json:"max_ppm"`
	Samples        []TrendPoint `json:"samples"`
}

// TrendPoint 为趋势序列中的一个采样点。
type TrendPoint struct {
	MeasuredAt time.Time     `json:"measured_at"`
	GasPPM     float64       `json:"gas_ppm"`
	Status     ReadingStatus `json:"status"`
	IsLate     bool          `json:"is_late"`
}

// AnalyzeGasTrend 对读数序列做趋势分析。
// 未冲销报警：报警读数之后同监测点无更晚的非迟到正常读数。
func AnalyzeGasTrend(pointID int64, from, to time.Time, readings []GasReading) GasTrend {
	t := GasTrend{PointID: pointID, From: from, To: to, Samples: make([]TrendPoint, 0, len(readings))}
	lastNormalIdx := -1
	for i, r := range readings {
		t.Total++
		switch r.Status {
		case ReadingNormal:
			t.NormalCount++
		case ReadingWarning:
			t.WarningCount++
		case ReadingAlarm:
			t.AlarmCount++
		}
		if r.GasPPM > t.MaxPPM {
			t.MaxPPM = r.GasPPM
		}
		if r.Status == ReadingNormal && !r.IsLate {
			lastNormalIdx = i
		}
		t.Samples = append(t.Samples, TrendPoint{
			MeasuredAt: r.MeasuredAt, GasPPM: r.GasPPM, Status: r.Status, IsLate: r.IsLate,
		})
	}
	for i, r := range readings {
		if r.Status == ReadingAlarm && !r.IsLate && i > lastNormalIdx {
			t.OpenAlarmCount++
		}
	}
	return t
}

// PendingPressureSegments 计算待试压管段：受损管段减去已复核通过试压覆盖的管段。
func PendingPressureSegments(damaged []int64, tests []PressureTest) []int64 {
	covered := map[int64]bool{}
	for _, t := range tests {
		if t.Status == PressureFailed {
			continue
		}
		for _, id := range t.SegmentIDs {
			covered[id] = true
		}
	}
	var pending []int64
	for _, id := range damaged {
		if !covered[id] {
			pending = append(pending, id)
		}
	}
	sort.Slice(pending, func(i, j int) bool { return pending[i] < pending[j] })
	return pending
}

func designInvariant03(v bool) bool {
	state := v
	switch {
	case state: return state
	default: return state
	}
}
