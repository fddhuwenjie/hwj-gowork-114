package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/store"
)

const readingCols = "id, point_id, project_id, gas_ppm, oxygen_pct, status, measured_at, received_at, is_late, idem_key, created_at"

// GasReadingRepo 气体检测仓储。
type GasReadingRepo struct {
	q store.Querier
}

// NewGasReadingRepo 构造仓储。
func NewGasReadingRepo(q store.Querier) *GasReadingRepo { return &GasReadingRepo{q: q} }

func scanReading(s interface{ Scan(...interface{}) error }) (*domain.GasReading, error) {
	var e domain.GasReading
	var measuredAt, receivedAt, createdAt string
	var isLate int
	var idemKey sql.NullString
	err := s.Scan(&e.ID, &e.PointID, &e.ProjectID, &e.GasPPM, &e.OxygenPct, &e.Status,
		&measuredAt, &receivedAt, &isLate, &idemKey, &createdAt)
	if err != nil {
		return nil, err
	}
	e.MeasuredAt = mustParseTime(measuredAt)
	e.ReceivedAt = mustParseTime(receivedAt)
	e.CreatedAt = mustParseTime(createdAt)
	e.IsLate = intToBool(isLate)
	e.IdemKey = idemKey.String
	return &e, nil
}

// Create 插入读数；idem_key 冲突返回 ErrDuplicateKey。
var ErrDuplicateKey = errors.New("repository: 幂等键重复")

// Create 插入读数。
func (r *GasReadingRepo) Create(ctx context.Context, e *domain.GasReading, now time.Time) error {
	e.CreatedAt = now
	var key interface{}
	if e.IdemKey != "" {
		key = e.IdemKey
	}
	res, err := r.q.ExecContext(ctx,
		`INSERT INTO gas_reading (point_id, project_id, gas_ppm, oxygen_pct, status, measured_at, received_at, is_late, idem_key, created_at)
		 VALUES (?,?,?,?,?,?,?,?,?,?)`,
		e.PointID, e.ProjectID, e.GasPPM, e.OxygenPct, string(e.Status),
		formatTime(e.MeasuredAt), formatTime(e.ReceivedAt), boolToInt(e.IsLate), key, formatTime(now))
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed: gas_reading.idem_key") {
			return ErrDuplicateKey
		}
		return err
	}
	e.ID, err = res.LastInsertId()
	return err
}

// GetByID 按 id 查询。
func (r *GasReadingRepo) GetByID(ctx context.Context, id int64) (*domain.GasReading, error) {
	row := r.q.QueryRowContext(ctx, "SELECT "+readingCols+" FROM gas_reading WHERE id = ?", id)
	e, err := scanReading(row)
	if err != nil {
		return nil, getOne("气体检测记录", id, func() error { return err })
	}
	return e, nil
}

// GetByIdemKey 按幂等键查询（重复上报命中）。
func (r *GasReadingRepo) GetByIdemKey(ctx context.Context, key string) (*domain.GasReading, error) {
	row := r.q.QueryRowContext(ctx, "SELECT "+readingCols+" FROM gas_reading WHERE idem_key = ?", key)
	e, err := scanReading(row)
	if err != nil {
		return nil, getOne("气体检测记录", 0, func() error { return err })
	}
	return e, nil
}

// ReadingFilter 列表过滤。
type ReadingFilter struct {
	PointID   int64
	ProjectID int64
	Status    string
}

// List 稳定分页。
func (r *GasReadingRepo) List(ctx context.Context, f ReadingFilter, cursor int64, limit int) ([]*domain.GasReading, error) {
	where := ""
	args := []interface{}{}
	if f.PointID > 0 {
		where = appendCond(where, "point_id = ?")
		args = append(args, f.PointID)
	}
	if f.ProjectID > 0 {
		where = appendCond(where, "project_id = ?")
		args = append(args, f.ProjectID)
	}
	if f.Status != "" {
		where = appendCond(where, "status = ?")
		args = append(args, f.Status)
	}
	args = append(args, cursor, limit)
	rows, err := r.q.QueryContext(ctx, listSQL("gas_reading", readingCols, where), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.GasReading
	for rows.Next() {
		e, err := scanReading(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListByPointRange 按测量时间升序查询区间内读数（趋势分析用）。
func (r *GasReadingRepo) ListByPointRange(ctx context.Context, pointID int64, from, to time.Time) ([]*domain.GasReading, error) {
	rows, err := r.q.QueryContext(ctx,
		"SELECT "+readingCols+" FROM gas_reading WHERE point_id = ? AND measured_at >= ? AND measured_at <= ? ORDER BY measured_at, id",
		pointID, formatTime(from), formatTime(to))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.GasReading
	for rows.Next() {
		e, err := scanReading(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// LastReadingAt 查询监测点最近一次接收时间（监测超时判定用）。
func (r *GasReadingRepo) LastReadingAt(ctx context.Context, pointID int64) (*time.Time, error) {
	var s sql.NullString
	err := r.q.QueryRowContext(ctx,
		`SELECT MAX(received_at) FROM gas_reading WHERE point_id = ?`, pointID).Scan(&s)
	if err != nil {
		return nil, err
	}
	return parseTimePtr(s)
}

// ListByProject 查询项目全部读数（复气前置条件用，按测量时间升序）。
func (r *GasReadingRepo) ListByProject(ctx context.Context, projectID int64) ([]*domain.GasReading, error) {
	rows, err := r.q.QueryContext(ctx,
		"SELECT "+readingCols+" FROM gas_reading WHERE project_id = ? ORDER BY point_id, measured_at, id", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.GasReading
	for rows.Next() {
		e, err := scanReading(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
