package domain

import "gasguard/internal/httpx"

// 领域常用错误，直接复用 HTTP 层统一错误结构。
var (
	ErrNotFound        = httpx.NotFound("资源不存在")
	ErrVersionConflict = httpx.Conflict("数据版本冲突，请刷新后重试")
	ErrInvalidStatus   = httpx.Conflict("当前状态不允许该操作")
	ErrFrozen          = httpx.Conflict("施工项目已冻结，不允许变更影响范围/方案/风险等级/监测规则")
	ErrOutageConflict  = httpx.Conflict("停气窗口与相邻施工冲突")
	ErrPermitActor     = httpx.Conflict("复气申请人与复核人必须为不同人员")
	ErrPrecondition    = httpx.Conflict("前置条件不满足")
)

// NotFoundf 构造带资源名的 404 错误。
func NotFoundf(name string, id int64) *httpx.APIError {
	return httpx.NotFound(name + " 不存在")
}

// Validationf 构造参数校验错误。
func Validationf(msg string) *httpx.APIError {
	return httpx.BadRequest(msg)
}

// Conflictf 构造业务冲突错误。
func Conflictf(msg string) *httpx.APIError {
	return httpx.Conflict(msg)
}

// PreconditionError 携带逐项检查明细的前置条件错误。
func PreconditionError(items interface{}) *httpx.APIError {
	return httpx.Conflict("恢复供气前置条件不满足").WithDetails(items)
}
