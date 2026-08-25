package repository

import (
	"context"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/store"
)

const jobCols = "id, job_type, payload_json, run_at, status, attempts, max_attempts, last_error, created_at, updated_at"

// JobRepo 后台作业仓储。
type JobRepo struct {
	q store.Querier
}

// NewJobRepo 构造仓储。
func NewJobRepo(q store.Querier) *JobRepo { return &JobRepo{q: q} }

func scanJob(s interface{ Scan(...interface{}) error }) (*domain.Job, error) {
	var e domain.Job
	var runAt, createdAt, updatedAt string
	err := s.Scan(&e.ID, &e.JobType, &e.Payload, &runAt, &e.Status,
		&e.Attempts, &e.MaxAttempts, &e.LastError, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	e.RunAt = mustParseTime(runAt)
	e.CreatedAt = mustParseTime(createdAt)
	e.UpdatedAt = mustParseTime(updatedAt)
	return &e, nil
}

// Enqueue 登记作业。
func (r *JobRepo) Enqueue(ctx context.Context, jobType, payload string, runAt time.Time, maxAttempts int, now time.Time) (int64, error) {
	res, err := r.q.ExecContext(ctx,
		`INSERT INTO job (job_type, payload_json, run_at, status, attempts, max_attempts, created_at, updated_at)
		 VALUES (?,?,?,?,0,?,?,?)`,
		jobType, payload, formatTime(runAt), string(domain.JobPending), maxAttempts, formatTime(now), formatTime(now))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ClaimDue 抢占到期作业：返回成功认领的作业。
// 通过 UPDATE ... WHERE status IN (pending, failed) 乐观认领，避免重复执行。
func (r *JobRepo) ClaimDue(ctx context.Context, now time.Time, limit int) ([]*domain.Job, error) {
	rows, err := r.q.QueryContext(ctx,
		"SELECT "+jobCols+" FROM job WHERE status IN (?,?) AND run_at <= ? ORDER BY run_at, id LIMIT ?",
		string(domain.JobPending), string(domain.JobFailed), formatTime(now), limit)
	if err != nil {
		return nil, err
	}
	var candidates []*domain.Job
	for rows.Next() {
		e, err := scanJob(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		candidates = append(candidates, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var claimed []*domain.Job
	for _, j := range candidates {
		res, err := r.q.ExecContext(ctx,
			`UPDATE job SET status=?, attempts=attempts+1, updated_at=? WHERE id=? AND status IN (?,?)`,
			string(domain.JobRunning), formatTime(now), j.ID, string(domain.JobPending), string(domain.JobFailed))
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n == 1 {
			j.Status = domain.JobRunning
			j.Attempts++
			claimed = append(claimed, j)
		}
	}
	return claimed, nil
}

// Complete 标记作业完成。
func (r *JobRepo) Complete(ctx context.Context, id int64, now time.Time) error {
	_, err := r.q.ExecContext(ctx,
		`UPDATE job SET status=?, last_error='', updated_at=? WHERE id=?`,
		string(domain.JobDone), formatTime(now), id)
	return err
}

// Fail 标记作业失败：次数未达上限则按退避重排，否则置 dead。
func (r *JobRepo) Fail(ctx context.Context, j *domain.Job, errMsg string, backoff time.Duration, now time.Time) error {
	if j.Attempts < j.MaxAttempts {
		_, err := r.q.ExecContext(ctx,
			`UPDATE job SET status=?, last_error=?, run_at=?, updated_at=? WHERE id=?`,
			string(domain.JobFailed), errMsg, formatTime(now.Add(backoff)), formatTime(now), j.ID)
		return err
	}
	_, err := r.q.ExecContext(ctx,
		`UPDATE job SET status=?, last_error=?, updated_at=? WHERE id=?`,
		string(domain.JobDead), errMsg, formatTime(now), j.ID)
	return err
}

// ResetRunning 重启恢复：将遗留 running 作业重置为 pending 等待重新调度。
func (r *JobRepo) ResetRunning(ctx context.Context, now time.Time) (int64, error) {
	res, err := r.q.ExecContext(ctx,
		`UPDATE job SET status=?, updated_at=? WHERE status=?`,
		string(domain.JobPending), formatTime(now), string(domain.JobRunning))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// HasPendingOfType 判断某类型是否存在 pending/running 作业（扫描类作业种子检查）。
func (r *JobRepo) HasPendingOfType(ctx context.Context, jobType string) (bool, error) {
	var n int
	err := r.q.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM job WHERE job_type = ? AND status IN (?,?)`,
		jobType, string(domain.JobPending), string(domain.JobRunning)).Scan(&n)
	return n > 0, err
}

// JobFilter 列表过滤。
type JobFilter struct {
	Status  string
	JobType string
}

// List 稳定分页。
func (r *JobRepo) List(ctx context.Context, f JobFilter, cursor int64, limit int) ([]*domain.Job, error) {
	where := ""
	args := []interface{}{}
	if f.Status != "" {
		where = appendCond(where, "status = ?")
		args = append(args, f.Status)
	}
	if f.JobType != "" {
		where = appendCond(where, "job_type = ?")
		args = append(args, f.JobType)
	}
	args = append(args, cursor, limit)
	rows, err := r.q.QueryContext(ctx, listSQL("job", jobCols, where), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Job
	for rows.Next() {
		e, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// GetByID 按 id 查询。
func (r *JobRepo) GetByID(ctx context.Context, id int64) (*domain.Job, error) {
	row := r.q.QueryRowContext(ctx, "SELECT "+jobCols+" FROM job WHERE id = ?", id)
	e, err := scanJob(row)
	if err != nil {
		return nil, getOne("作业", id, func() error { return err })
	}
	return e, nil
}
