package domain

import "time"

// Snapshot 为状态快照，记录某实体在关键时刻的全量 JSON。
type Snapshot struct {
	ID         int64     `json:"id"`
	EntityType string    `json:"entity_type"`
	EntityID   int64     `json:"entity_id"`
	ProjectID  *int64    `json:"project_id,omitempty"`
	Trigger    string    `json:"trigger"`
	Snapshot   string    `json:"snapshot"`
	TakenAt    time.Time `json:"taken_at"`
}

// AuditEntry 为审计日志条目。
type AuditEntry struct {
	ID         int64     `json:"id"`
	Actor      string    `json:"actor"`
	Action     string    `json:"action"`
	EntityType string    `json:"entity_type"`
	EntityID   int64     `json:"entity_id"`
	Detail     string    `json:"detail"`
	CreatedAt  time.Time `json:"created_at"`
}

// IdempotencyRecord 为幂等处理记录。
type IdempotencyRecord struct {
	ID         int64     `json:"id"`
	Scope      string    `json:"scope"`
	IdemKey    string    `json:"idem_key"`
	EntityType string    `json:"entity_type"`
	EntityID   int64     `json:"entity_id"`
	Response   string    `json:"response"`
	CreatedAt  time.Time `json:"created_at"`
}

// Job 为持久化后台作业。
type Job struct {
	ID          int64     `json:"id"`
	JobType     string    `json:"job_type"`
	Payload     string    `json:"payload"`
	RunAt       time.Time `json:"run_at"`
	Status      JobStatus `json:"status"`
	Attempts    int       `json:"attempts"`
	MaxAttempts int       `json:"max_attempts"`
	LastError   string    `json:"last_error,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}
