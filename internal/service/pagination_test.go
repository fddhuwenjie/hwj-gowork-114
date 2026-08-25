package service

import (
	"fmt"
	"testing"
	"time"

	"gasguard/internal/domain"
	"gasguard/internal/repository"
	"gasguard/internal/testutil"
)

// TestStablePagination 稳定分页：游标翻页不重不漏，顺序稳定。
func TestStablePagination(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	network := NewNetworkService(f.env)

	// 夹具已有 2 个管段，再建 23 个共 25 个
	for i := 0; i < 23; i++ {
		seg := &domain.Segment{
			Code: fmt.Sprintf("SEG-P%03d", i), Name: "分页测试段", Material: "PE",
			DiameterMM: 110, PressureLevel: "low", Region: "浦西",
			StartLng: 121.01 + float64(i)*0.001, StartLat: 31.01,
			EndLng: 121.011 + float64(i)*0.001, EndLat: 31.011,
		}
		must(t, network.CreateSegment(ctx, seg, testActor))
	}

	// 每页 10 条，翻 3 页
	seen := map[int64]bool{}
	var cursor int64
	pages := 0
	for {
		items, err := network.ListSegments(ctx, repository.SegmentFilter{}, cursor, 10)
		must(t, err)
		pages++
		hasMore := len(items) > 10
		show := items
		if hasMore {
			show = items[:10]
		}
		for _, s := range show {
			if seen[s.ID] {
				t.Fatalf("分页出现重复记录: %d", s.ID)
			}
			if s.ID <= cursor && cursor != 0 {
				t.Fatalf("分页顺序不稳定: id=%d cursor=%d", s.ID, cursor)
			}
			seen[s.ID] = true
		}
		if !hasMore {
			break
		}
		cursor = show[len(show)-1].ID
		if pages > 10 {
			t.Fatalf("分页未收敛")
		}
	}
	if len(seen) != 25 {
		t.Fatalf("分页总数错误: %d", len(seen))
	}
	if pages != 3 {
		t.Fatalf("25 条每页 10 条应为 3 页，实际 %d", pages)
	}

	// 过滤条件与分页组合
	items, err := network.ListSegments(ctx, repository.SegmentFilter{Region: "浦西"}, 0, 100)
	must(t, err)
	if len(items) != 23 {
		t.Fatalf("区域过滤数量错误: %d", len(items))
	}
}

// TestImpactComputation 影响区段计算：距离判定与等级划分。
func TestImpactComputation(t *testing.T) {
	env, _ := newEnv(t)
	ctx := testCtx()
	network := NewNetworkService(env)
	project := NewProjectService(env)

	// 近管段（距离≈0）、远管段（约 1km，超出半径）
	near := &domain.Segment{
		Code: "IMP-N", Name: "近管段", Material: "steel", DiameterMM: 300, PressureLevel: "medium",
		StartLng: 120.999, StartLat: 30.999, EndLng: 121.001, EndLat: 31.001,
	}
	must(t, network.CreateSegment(ctx, near, testActor))
	far := &domain.Segment{
		Code: "IMP-F", Name: "远管段", Material: "steel", DiameterMM: 300, PressureLevel: "medium",
		StartLng: 121.01, StartLat: 31.01, EndLng: 121.012, EndLat: 31.012,
	}
	must(t, network.CreateSegment(ctx, far, testActor))

	p := &domain.Project{
		Code: "IMP-P", Name: "影响计算测试", Contractor: "测试方",
		Lng: 121.0, Lat: 31.0, RadiusM: 300,
		StartAt: testutil.BaseTime.Add(24 * time.Hour), EndAt: testutil.BaseTime.Add(72 * time.Hour),
	}
	must(t, project.Create(ctx, p, testActor))
	items, err := project.ComputeImpact(ctx, p.ID, testActor)
	must(t, err)
	if len(items) != 1 || items[0].SegmentID != near.ID {
		t.Fatalf("影响计算应只命中近管段: %+v", items)
	}
	if items[0].ImpactLevel != domain.ImpactHigh {
		t.Fatalf("距离≈0 应为高影响: %s", items[0].ImpactLevel)
	}
}
