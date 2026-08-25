package domain

import "time"

// Station 为调压站。
type Station struct {
	ID             int64         `json:"id"`
	Code           string        `json:"code"`
	Name           string        `json:"name"`
	InletPressure  string        `json:"inlet_pressure"`
	OutletPressure string        `json:"outlet_pressure"`
	Status         StationStatus `json:"status"`
	Address        string        `json:"address"`
	Version        int64         `json:"version"`
	CreatedAt      time.Time     `json:"created_at"`
	UpdatedAt      time.Time     `json:"updated_at"`
}

// Validate 校验调压站必填字段。
func (s *Station) Validate() error {
	if s.Code == "" || s.Name == "" {
		return Validationf("调压站编号与名称必填")
	}
	if s.InletPressure == "" || s.OutletPressure == "" {
		return Validationf("进/出口压力级制必填")
	}
	return nil
}

// CanTransit 调压站状态在 running/standby/maintenance 间切换。
func (s *Station) CanTransit(to StationStatus) bool {
	switch to {
	case StationRunning, StationStandby, StationMaintenance:
		return s.Status != to
	}
	return false
}
