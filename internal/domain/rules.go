package domain

import (
	"fmt"

	"gasguard/internal/httpx"
)

// EnsureTransit 校验状态流转，非法时返回统一冲突错误。
func EnsureTransit(ok bool, entity string, from, to interface{}) error {
	if !ok {
		return httpx.Conflict(fmt.Sprintf("%s 状态不允许从 %v 流转到 %v", entity, from, to))
	}
	return nil
}

// ImpactLevelFor 按距离与影响半径的比例评定影响等级。
func ImpactLevelFor(distanceM, radiusM float64) ImpactLevel {
	if radiusM <= 0 {
		return ImpactLow
	}
	ratio := distanceM / radiusM
	switch {
	case ratio <= 0.3:
		return ImpactHigh
	case ratio <= 0.7:
		return ImpactMedium
	default:
		return ImpactLow
	}
}

// CheckValveResettable 判断项目受影响管段上的阀门是否全部复位到 open。
// 返回未复位阀门编号列表。
func CheckValveResettable(valves []Valve) []string {
	notReset := make([]string, 0, len(valves))
	for _, v := range valves {
		if v.Status != ValveOpen {
			notReset = append(notReset, v.Code)
		}
	}
	return notReset
}
