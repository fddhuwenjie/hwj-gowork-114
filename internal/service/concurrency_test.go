package service

import (
	"testing"

	"gasguard/internal/domain"
)

// TestOptimisticLockSegment 管段更新乐观锁：旧版本写入必须冲突。
func TestOptimisticLockSegment(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	network := NewNetworkService(f.env)

	seg, err := network.GetSegment(ctx, f.segment.ID)
	must(t, err)

	// 两个并发读取者拿到同一版本
	v1 := *seg
	v2 := *seg
	v1.Name = "改名A"
	must(t, network.UpdateSegment(ctx, &v1, testActor))

	v2.Name = "改名B"
	err = network.UpdateSegment(ctx, &v2, testActor)
	if err != domain.ErrVersionConflict {
		t.Fatalf("过期版本更新应冲突，实际: %v", err)
	}

	// 最新版本可更新
	seg, err = network.GetSegment(ctx, f.segment.ID)
	must(t, err)
	seg.Name = "改名C"
	must(t, network.UpdateSegment(ctx, seg, testActor))
	if seg.Version != v1.Version+1 {
		t.Fatalf("版本号应递增: %d", seg.Version)
	}
}

// TestOptimisticLockProjectAction 项目动作携带过期版本号必须冲突。
func TestOptimisticLockProjectAction(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	project := NewProjectService(f.env)

	err := project.File(ctx, f.project.ID, f.project.Version+5, testActor)
	if err != domain.ErrVersionConflict {
		t.Fatalf("过期版本动作应冲突，实际: %v", err)
	}
	must(t, project.File(ctx, f.project.ID, f.project.Version, testActor))
	// 再次用旧版本提交
	err = project.File(ctx, f.project.ID, f.project.Version, testActor)
	if err != domain.ErrVersionConflict {
		t.Fatalf("重复使用旧版本应冲突，实际: %v", err)
	}
}

// TestBriefingIdempotency 交底确认幂等：同键返回首次结果，异键拒绝。
func TestBriefingIdempotency(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toApproved(t)
	briefing := NewBriefingService(f.env)

	b := &domain.SiteBriefing{ProjectID: f.project.ID, BriefedBy: testActor, Content: "交底内容"}
	must(t, briefing.Create(ctx, b, testActor))

	r1, err := briefing.Confirm(ctx, b.ID, f.project.Version, "idem-b-1", testActor)
	must(t, err)
	if r1.Duplicated {
		t.Fatalf("首次确认不应判定重复")
	}
	// 同键重复 → 幂等返回
	r2, err := briefing.Confirm(ctx, b.ID, f.project.Version, "idem-b-1", testActor)
	must(t, err)
	if !r2.Duplicated || r2.Briefing.ID != r1.Briefing.ID {
		t.Fatalf("同键重复确认应幂等返回首次结果")
	}
	// 异键重复 → 拒绝
	if _, err := briefing.Confirm(ctx, b.ID, f.project.Version, "idem-b-2", testActor); err == nil {
		t.Fatalf("异键重复确认应被拒绝")
	}
}

// TestFrozenProjectImmutable 冻结后项目关键属性不可变更（状态机约束）。
func TestFrozenProjectImmutable(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	f.toApproved(t)
	project := NewProjectService(f.env)

	// 已审批状态不能重新备案
	f.reload(t)
	if err := project.File(ctx, f.project.ID, f.project.Version, testActor); err == nil {
		t.Fatalf("冻结后不应允许重新备案")
	}
	// 影响范围不可重算
	if _, err := project.ComputeImpact(ctx, f.project.ID, testActor); err != domain.ErrFrozen {
		t.Fatalf("冻结后重算影响应返回 ErrFrozen，实际: %v", err)
	}
}

// TestInvalidStatusTransition 非法状态流转返回冲突。
func TestInvalidStatusTransition(t *testing.T) {
	f := setupBase(t)
	ctx := testCtx()
	network := NewNetworkService(f.env)

	// 管段 in_service → in_service 非法
	if err := network.TransitSegmentStatus(ctx, f.segment.ID, f.segment.Version, domain.SegmentInService, testActor); err == nil {
		t.Fatalf("同状态流转应被拒绝")
	}
	// retired 终态不可再流转
	must(t, network.TransitSegmentStatus(ctx, f.segment.ID, f.segment.Version, domain.SegmentRetired, testActor))
	seg, err := network.GetSegment(ctx, f.segment.ID)
	must(t, err)
	if err := network.TransitSegmentStatus(ctx, seg.ID, seg.Version, domain.SegmentInService, testActor); err == nil {
		t.Fatalf("终态不应允许流转")
	}
}
