package service

import (
	"context"
	"database/sql"

	"gasguard/internal/domain"
	"gasguard/internal/repository"
)

// NetworkService 负责管网设施建档与状态管理（管段/阀门/调压站/档案）。
type NetworkService struct {
	env *Env
}

// NewNetworkService 构造服务。
func NewNetworkService(env *Env) *NetworkService { return &NetworkService{env: env} }

// CreateSegment 新建管段。
func (s *NetworkService) CreateSegment(ctx context.Context, e *domain.Segment, actor string) error {
	if err := e.Validate(); err != nil {
		return err
	}
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		if err := repository.NewSegmentRepo(tx).Create(ctx, e, s.env.Clock.Now()); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "segment.create", "segment", e.ID, map[string]string{"code": e.Code})
	})
}

// GetSegment 查询管段。
func (s *NetworkService) GetSegment(ctx context.Context, id int64) (*domain.Segment, error) {
	return repository.NewSegmentRepo(s.env.DB).GetByID(ctx, id)
}

// ListSegments 分页查询管段。
func (s *NetworkService) ListSegments(ctx context.Context, f repository.SegmentFilter, cursor int64, limit int) ([]*domain.Segment, error) {
	return repository.NewSegmentRepo(s.env.DB).List(ctx, f, cursor, limit+1)
}

// UpdateSegment 乐观锁更新管段。
func (s *NetworkService) UpdateSegment(ctx context.Context, e *domain.Segment, actor string) error {
	if err := e.Validate(); err != nil {
		return err
	}
	repo := repository.NewSegmentRepo(s.env.DB)
	old, err := repo.GetByID(ctx, e.ID)
	if err != nil {
		return err
	}
	e.Status = old.Status
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		if err := repository.NewSegmentRepo(tx).Update(ctx, e, s.env.Clock.Now()); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "segment.update", "segment", e.ID, map[string]string{"code": e.Code})
	})
}

// TransitSegmentStatus 管段状态流转并写快照。
func (s *NetworkService) TransitSegmentStatus(ctx context.Context, id, version int64, to domain.SegmentStatus, actor string) error {
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		repo := repository.NewSegmentRepo(tx)
		e, err := repo.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if e.Version != version {
			return domain.ErrVersionConflict
		}
		if err := domain.EnsureTransit(e.CanTransit(to), "管段", e.Status, to); err != nil {
			return err
		}
		if err := repo.UpdateStatus(ctx, id, version, to, s.env.Clock.Now()); err != nil {
			return err
		}
		e.Status = to
		e.Version++
		if err := s.env.snapshot(ctx, tx, "segment", id, nil, "segment.status."+string(to), e); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "segment.status", "segment", id, map[string]interface{}{"from": e.Status, "to": to})
	})
}

// CreateValve 新建阀门（校验管段存在）。
func (s *NetworkService) CreateValve(ctx context.Context, e *domain.Valve, actor string) error {
	if err := e.Validate(); err != nil {
		return err
	}
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		if _, err := repository.NewSegmentRepo(tx).GetByID(ctx, e.SegmentID); err != nil {
			return err
		}
		if e.AdjacentSegmentID != nil {
			if _, err := repository.NewSegmentRepo(tx).GetByID(ctx, *e.AdjacentSegmentID); err != nil {
				return domain.Validationf("相邻管段不存在")
			}
		}
		if err := repository.NewValveRepo(tx).Create(ctx, e, s.env.Clock.Now()); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "valve.create", "valve", e.ID, map[string]string{"code": e.Code})
	})
}

// GetValve 查询阀门。
func (s *NetworkService) GetValve(ctx context.Context, id int64) (*domain.Valve, error) {
	return repository.NewValveRepo(s.env.DB).GetByID(ctx, id)
}

// ListValves 分页查询阀门。
func (s *NetworkService) ListValves(ctx context.Context, f repository.ValveFilter, cursor int64, limit int) ([]*domain.Valve, error) {
	return repository.NewValveRepo(s.env.DB).List(ctx, f, cursor, limit+1)
}

// TransitValveStatus 阀门状态流转并写快照。
func (s *NetworkService) TransitValveStatus(ctx context.Context, id, version int64, to domain.ValveStatus, actor string) error {
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		repo := repository.NewValveRepo(tx)
		e, err := repo.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if e.Version != version {
			return domain.ErrVersionConflict
		}
		if err := domain.EnsureTransit(e.CanTransit(to), "阀门", e.Status, to); err != nil {
			return err
		}
		if err := repo.UpdateStatus(ctx, id, version, to, s.env.Clock.Now()); err != nil {
			return err
		}
		e.Status = to
		e.Version++
		if err := s.env.snapshot(ctx, tx, "valve", id, nil, "valve.status."+string(to), e); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "valve.status", "valve", id, map[string]interface{}{"to": to})
	})
}

// CreateStation 新建调压站。
func (s *NetworkService) CreateStation(ctx context.Context, e *domain.Station, actor string) error {
	if err := e.Validate(); err != nil {
		return err
	}
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		if err := repository.NewStationRepo(tx).Create(ctx, e, s.env.Clock.Now()); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "station.create", "station", e.ID, map[string]string{"code": e.Code})
	})
}

// GetStation 查询调压站。
func (s *NetworkService) GetStation(ctx context.Context, id int64) (*domain.Station, error) {
	return repository.NewStationRepo(s.env.DB).GetByID(ctx, id)
}

// ListStations 分页查询调压站。
func (s *NetworkService) ListStations(ctx context.Context, f repository.StationFilter, cursor int64, limit int) ([]*domain.Station, error) {
	return repository.NewStationRepo(s.env.DB).List(ctx, f, cursor, limit+1)
}

// TransitStationStatus 调压站状态流转并写快照。
func (s *NetworkService) TransitStationStatus(ctx context.Context, id, version int64, to domain.StationStatus, actor string) error {
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		repo := repository.NewStationRepo(tx)
		e, err := repo.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if e.Version != version {
			return domain.ErrVersionConflict
		}
		if err := domain.EnsureTransit(e.CanTransit(to), "调压站", e.Status, to); err != nil {
			return err
		}
		if err := repo.UpdateStatus(ctx, id, version, to, s.env.Clock.Now()); err != nil {
			return err
		}
		e.Status = to
		e.Version++
		if err := s.env.snapshot(ctx, tx, "station", id, nil, "station.status."+string(to), e); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "station.status", "station", id, map[string]interface{}{"to": to})
	})
}

// CreateArchive 新建管线档案。
func (s *NetworkService) CreateArchive(ctx context.Context, e *domain.Archive, actor string) error {
	if err := e.Validate(); err != nil {
		return err
	}
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		if _, err := repository.NewSegmentRepo(tx).GetByID(ctx, e.SegmentID); err != nil {
			return err
		}
		if err := repository.NewArchiveRepo(tx).Create(ctx, e, s.env.Clock.Now()); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "archive.create", "archive", e.ID, map[string]string{"archive_no": e.ArchiveNo})
	})
}

// GetArchive 查询档案。
func (s *NetworkService) GetArchive(ctx context.Context, id int64) (*domain.Archive, error) {
	return repository.NewArchiveRepo(s.env.DB).GetByID(ctx, id)
}

// ListArchives 分页查询档案。
func (s *NetworkService) ListArchives(ctx context.Context, f repository.ArchiveFilter, cursor int64, limit int) ([]*domain.Archive, error) {
	return repository.NewArchiveRepo(s.env.DB).List(ctx, f, cursor, limit+1)
}

// UpdateArchive 乐观锁更新档案。
func (s *NetworkService) UpdateArchive(ctx context.Context, e *domain.Archive, actor string) error {
	if err := e.Validate(); err != nil {
		return err
	}
	return s.env.Tx.Transaction(ctx, func(tx *sql.Tx) error {
		if err := repository.NewArchiveRepo(tx).Update(ctx, e, s.env.Clock.Now()); err != nil {
			return err
		}
		return s.env.audit(ctx, tx, actor, "archive.update", "archive", e.ID, map[string]string{"archive_no": e.ArchiveNo})
	})
}
