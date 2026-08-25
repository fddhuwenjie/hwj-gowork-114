package repository

import (
	"context"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/store"
)

const stationCols = "id, code, name, inlet_pressure, outlet_pressure, status, address, version, created_at, updated_at"

// StationRepo 调压站仓储。
type StationRepo struct {
	q store.Querier
}

// NewStationRepo 构造仓储。
func NewStationRepo(q store.Querier) *StationRepo { return &StationRepo{q: q} }

func scanStation(s interface{ Scan(...interface{}) error }) (*domain.Station, error) {
	var e domain.Station
	var createdAt, updatedAt string
	err := s.Scan(&e.ID, &e.Code, &e.Name, &e.InletPressure, &e.OutletPressure,
		&e.Status, &e.Address, &e.Version, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	e.CreatedAt = mustParseTime(createdAt)
	e.UpdatedAt = mustParseTime(updatedAt)
	return &e, nil
}

// Create 插入调压站。
func (r *StationRepo) Create(ctx context.Context, e *domain.Station, now time.Time) error {
	e.CreatedAt, e.UpdatedAt = now, now
	e.Version = 1
	if e.Status == "" {
		e.Status = domain.StationRunning
	}
	res, err := r.q.ExecContext(ctx,
		`INSERT INTO regulator_station (code, name, inlet_pressure, outlet_pressure, status, address, version, created_at, updated_at)
		 VALUES (?,?,?,?,?,?,1,?,?)`,
		e.Code, e.Name, e.InletPressure, e.OutletPressure, e.Status, e.Address,
		formatTime(now), formatTime(now))
	if err != nil {
		return err
	}
	e.ID, err = res.LastInsertId()
	return err
}

// GetByID 按 id 查询。
func (r *StationRepo) GetByID(ctx context.Context, id int64) (*domain.Station, error) {
	row := r.q.QueryRowContext(ctx, "SELECT "+stationCols+" FROM regulator_station WHERE id = ?", id)
	e, err := scanStation(row)
	if err != nil {
		return nil, getOne("调压站", id, func() error { return err })
	}
	return e, nil
}

// UpdateStatus 乐观锁更新状态。
func (r *StationRepo) UpdateStatus(ctx context.Context, id, version int64, to domain.StationStatus, now time.Time) error {
	return execOptimistic(ctx, r.q,
		`UPDATE regulator_station SET status=?, version=version+1, updated_at=? WHERE id=? AND version=?`,
		string(to), formatTime(now), id, version)
}

// StationFilter 列表过滤。
type StationFilter struct {
	Status string
}

// List 稳定分页。
func (r *StationRepo) List(ctx context.Context, f StationFilter, cursor int64, limit int) ([]*domain.Station, error) {
	where := ""
	args := []interface{}{}
	if f.Status != "" {
		where = appendCond(where, "status = ?")
		args = append(args, f.Status)
	}
	args = append(args, cursor, limit)
	rows, err := r.q.QueryContext(ctx, listSQL("regulator_station", stationCols, where), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Station
	for rows.Next() {
		e, err := scanStation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
