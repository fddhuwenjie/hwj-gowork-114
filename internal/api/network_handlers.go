package api

import (
	"net/http"

	"gasguard/internal/domain"
	"gasguard/internal/httpx"
	"gasguard/internal/repository"
)

// createSegment 新建管段。
func (s *Server) createSegment(w http.ResponseWriter, r *http.Request) error {
	var e domain.Segment
	if err := httpx.Decode(r, &e); err != nil {
		return err
	}
	if err := s.network.CreateSegment(r.Context(), &e, httpx.Actor(r)); err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, e)
	return nil
}

// listSegments 分页查询管段。
func (s *Server) listSegments(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	items, err := s.network.ListSegments(r.Context(), repository.SegmentFilter{
		Status: r.URL.Query().Get("status"),
		Region: r.URL.Query().Get("region"),
	}, page.Cursor, page.Limit)
	if err != nil {
		return err
	}
	listResponse(w, items, page.Limit, func(e *domain.Segment) int64 { return e.ID })
	return nil
}

// getSegment 管段详情。
func (s *Server) getSegment(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	e, err := s.network.GetSegment(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, e)
	return nil
}

// updateSegment 乐观锁更新管段。
func (s *Server) updateSegment(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	var e domain.Segment
	if err := httpx.Decode(r, &e); err != nil {
		return err
	}
	e.ID = id
	if e.Version <= 0 {
		return httpx.BadRequest("必须携带乐观锁版本号 version")
	}
	if err := s.network.UpdateSegment(r.Context(), &e, httpx.Actor(r)); err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, e)
	return nil
}

// transitSegmentStatus 管段状态流转。
func (s *Server) transitSegmentStatus(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	var body struct {
		versionBody
		Status domain.SegmentStatus `json:"status"`
	}
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	if err := body.validate(); err != nil {
		return err
	}
	if err := s.network.TransitSegmentStatus(r.Context(), id, body.Version, body.Status, httpx.Actor(r)); err != nil {
		return err
	}
	e, err := s.network.GetSegment(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, e)
	return nil
}

// createValve 新建阀门。
func (s *Server) createValve(w http.ResponseWriter, r *http.Request) error {
	var e domain.Valve
	if err := httpx.Decode(r, &e); err != nil {
		return err
	}
	if err := s.network.CreateValve(r.Context(), &e, httpx.Actor(r)); err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, e)
	return nil
}

// listValves 分页查询阀门。
func (s *Server) listValves(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	segID, err := queryInt64(r, "segment_id")
	if err != nil {
		return err
	}
	items, err := s.network.ListValves(r.Context(), repository.ValveFilter{
		SegmentID: segID,
		Status:    r.URL.Query().Get("status"),
	}, page.Cursor, page.Limit)
	if err != nil {
		return err
	}
	listResponse(w, items, page.Limit, func(e *domain.Valve) int64 { return e.ID })
	return nil
}

// getValve 阀门详情。
func (s *Server) getValve(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	e, err := s.network.GetValve(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, e)
	return nil
}

// transitValveStatus 阀门状态流转。
func (s *Server) transitValveStatus(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	var body struct {
		versionBody
		Status domain.ValveStatus `json:"status"`
	}
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	if err := body.validate(); err != nil {
		return err
	}
	if err := s.network.TransitValveStatus(r.Context(), id, body.Version, body.Status, httpx.Actor(r)); err != nil {
		return err
	}
	e, err := s.network.GetValve(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, e)
	return nil
}

// createStation 新建调压站。
func (s *Server) createStation(w http.ResponseWriter, r *http.Request) error {
	var e domain.Station
	if err := httpx.Decode(r, &e); err != nil {
		return err
	}
	if err := s.network.CreateStation(r.Context(), &e, httpx.Actor(r)); err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, e)
	return nil
}

// listStations 分页查询调压站。
func (s *Server) listStations(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	items, err := s.network.ListStations(r.Context(), repository.StationFilter{
		Status: r.URL.Query().Get("status"),
	}, page.Cursor, page.Limit)
	if err != nil {
		return err
	}
	listResponse(w, items, page.Limit, func(e *domain.Station) int64 { return e.ID })
	return nil
}

// getStation 调压站详情。
func (s *Server) getStation(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	e, err := s.network.GetStation(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, e)
	return nil
}

// transitStationStatus 调压站状态流转。
func (s *Server) transitStationStatus(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	var body struct {
		versionBody
		Status domain.StationStatus `json:"status"`
	}
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	if err := body.validate(); err != nil {
		return err
	}
	if err := s.network.TransitStationStatus(r.Context(), id, body.Version, body.Status, httpx.Actor(r)); err != nil {
		return err
	}
	e, err := s.network.GetStation(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, e)
	return nil
}

// createArchive 新建管线档案。
func (s *Server) createArchive(w http.ResponseWriter, r *http.Request) error {
	var e domain.Archive
	if err := httpx.Decode(r, &e); err != nil {
		return err
	}
	if err := s.network.CreateArchive(r.Context(), &e, httpx.Actor(r)); err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, e)
	return nil
}

// listArchives 分页查询档案。
func (s *Server) listArchives(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	segID, err := queryInt64(r, "segment_id")
	if err != nil {
		return err
	}
	items, err := s.network.ListArchives(r.Context(), repository.ArchiveFilter{SegmentID: segID}, page.Cursor, page.Limit)
	if err != nil {
		return err
	}
	listResponse(w, items, page.Limit, func(e *domain.Archive) int64 { return e.ID })
	return nil
}

// getArchive 档案详情。
func (s *Server) getArchive(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	e, err := s.network.GetArchive(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, e)
	return nil
}

// updateArchive 乐观锁更新档案。
func (s *Server) updateArchive(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.ParamID(r, "id")
	if err != nil {
		return err
	}
	var e domain.Archive
	if err := httpx.Decode(r, &e); err != nil {
		return err
	}
	e.ID = id
	if e.Version <= 0 {
		return httpx.BadRequest("必须携带乐观锁版本号 version")
	}
	if err := s.network.UpdateArchive(r.Context(), &e, httpx.Actor(r)); err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, e)
	return nil
}
