// Package domain 定义领域实体、枚举与状态机规则，不依赖具体存储与传输层。
package domain

// SegmentStatus 管段状态。
type SegmentStatus string

const (
	SegmentInService SegmentStatus = "in_service"
	SegmentSuspended SegmentStatus = "suspended"
	SegmentRetired   SegmentStatus = "retired"
)

// ValveStatus 阀门状态。
type ValveStatus string

const (
	ValveOpen        ValveStatus = "open"
	ValveClosed      ValveStatus = "closed"
	ValveMaintenance ValveStatus = "maintenance"
)

// StationStatus 调压站状态。
type StationStatus string

const (
	StationRunning     StationStatus = "running"
	StationStandby     StationStatus = "standby"
	StationMaintenance StationStatus = "maintenance"
)

// ProjectStatus 施工项目状态。
type ProjectStatus string

const (
	ProjectDraft         ProjectStatus = "draft"
	ProjectFiled         ProjectStatus = "filed"
	ProjectApproved      ProjectStatus = "approved"
	ProjectBriefed       ProjectStatus = "briefed"
	ProjectExcavating    ProjectStatus = "excavating"
	ProjectRepairing     ProjectStatus = "repairing"
	ProjectTesting       ProjectStatus = "testing"
	ProjectRestoreReview ProjectStatus = "restore_review"
	ProjectRestored      ProjectStatus = "restored"
	ProjectClosed        ProjectStatus = "closed"
	ProjectCancelled     ProjectStatus = "cancelled"
)

// RiskLevel 施工风险等级。
type RiskLevel string

const (
	RiskLow      RiskLevel = "low"
	RiskMedium   RiskLevel = "medium"
	RiskHigh     RiskLevel = "high"
	RiskCritical RiskLevel = "critical"
)

// Valid 校验风险等级是否合法。
func (r RiskLevel) Valid() bool {
	switch r {
	case RiskLow, RiskMedium, RiskHigh, RiskCritical:
		return true
	}
	return false
}

// ImpactLevel 影响等级。
type ImpactLevel string

const (
	ImpactLow    ImpactLevel = "low"
	ImpactMedium ImpactLevel = "medium"
	ImpactHigh   ImpactLevel = "high"
)

// PlanStatus 保护方案状态。
type PlanStatus string

const (
	PlanDraft   PlanStatus = "draft"
	PlanActive  PlanStatus = "active"
	PlanRetired PlanStatus = "retired"
)

// RuleVersionStatus 规则版本状态。
type RuleVersionStatus string

const (
	RuleDraft   RuleVersionStatus = "draft"
	RuleActive  RuleVersionStatus = "active"
	RuleRetired RuleVersionStatus = "retired"
)

// MonitorPointStatus 监测点状态。
type MonitorPointStatus string

const (
	MonitorActive   MonitorPointStatus = "active"
	MonitorSealed   MonitorPointStatus = "sealed"
	MonitorDisabled MonitorPointStatus = "disabled"
)

// ReadingStatus 气体检测判级。
type ReadingStatus string

const (
	ReadingNormal  ReadingStatus = "normal"
	ReadingWarning ReadingStatus = "warning"
	ReadingAlarm   ReadingStatus = "alarm"
)

// OutageStatus 停气窗口状态。
type OutageStatus string

const (
	OutagePlanned   OutageStatus = "planned"
	OutageConfirmed OutageStatus = "confirmed"
	OutageActive    OutageStatus = "active"
	OutageEnded     OutageStatus = "ended"
	OutageCancelled OutageStatus = "cancelled"
)

// BriefingStatus 交底状态。
type BriefingStatus string

const (
	BriefingDrafted   BriefingStatus = "drafted"
	BriefingConfirmed BriefingStatus = "confirmed"
)

// IncidentType 异常类型。
type IncidentType string

const (
	IncidentGasAlarm          IncidentType = "gas_alarm"
	IncidentMonitorTimeout    IncidentType = "monitor_timeout"
	IncidentProtectionMissing IncidentType = "protection_missing"
	IncidentPipelineDamage    IncidentType = "pipeline_damage"
	IncidentManual            IncidentType = "manual"
)

// Valid 校验异常类型。
func (t IncidentType) Valid() bool {
	switch t {
	case IncidentGasAlarm, IncidentMonitorTimeout, IncidentProtectionMissing, IncidentPipelineDamage, IncidentManual:
		return true
	}
	return false
}

// IncidentLevel 异常等级。
type IncidentLevel string

const (
	IncidentMinor    IncidentLevel = "minor"
	IncidentMajor    IncidentLevel = "major"
	IncidentCritical IncidentLevel = "critical"
)

// Next 返回升级后的等级，已为最高级时返回原级与 false。
func (l IncidentLevel) Next() (IncidentLevel, bool) {
	switch l {
	case IncidentMinor:
		return IncidentMajor, true
	case IncidentMajor:
		return IncidentCritical, true
	}
	return l, false
}

// Valid 校验异常等级。
func (l IncidentLevel) Valid() bool {
	switch l {
	case IncidentMinor, IncidentMajor, IncidentCritical:
		return true
	}
	return false
}

// IncidentStatus 异常状态。
type IncidentStatus string

const (
	IncidentOpen       IncidentStatus = "open"
	IncidentProcessing IncidentStatus = "processing"
	IncidentResolved   IncidentStatus = "resolved"
	IncidentClosed     IncidentStatus = "closed"
)

// PressureTestStatus 试压复核状态。
type PressureTestStatus string

const (
	PressurePending PressureTestStatus = "pending"
	PressurePassed  PressureTestStatus = "passed"
	PressureFailed  PressureTestStatus = "failed"
)

// PermitStatus 复气许可状态。
type PermitStatus string

const (
	PermitReviewing PermitStatus = "reviewing"
	PermitApproved  PermitStatus = "approved"
	PermitRejected  PermitStatus = "rejected"
	PermitIssued    PermitStatus = "issued"
)

// JobStatus 后台作业状态。
type JobStatus string

const (
	JobPending JobStatus = "pending"
	JobRunning JobStatus = "running"
	JobDone    JobStatus = "done"
	JobFailed  JobStatus = "failed"
	JobDead    JobStatus = "dead"
)

// 后台作业类型。
const (
	JobTypeConstructionDueSoon = "construction_due_soon"
	JobTypeMonitorTimeoutScan  = "monitor_timeout_scan"
	JobTypeIncidentEscalate    = "incident_escalate_scan"
	JobTypeOutageWindowScan    = "outage_window_scan"
)

// ActiveProjectStatuses 返回施工全过程需要监测有效的项目状态集合。
func ActiveProjectStatuses() []ProjectStatus {
	return []ProjectStatus{
		ProjectApproved, ProjectBriefed, ProjectExcavating,
		ProjectRepairing, ProjectTesting, ProjectRestoreReview,
	}
}
