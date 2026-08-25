// Package jobs 提供持久化后台作业调度：临期提醒、监测超时、异常升级、
// 停气窗口扫描与失败重试，全部作业落库，进程重启后可恢复继续执行。
package jobs

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"gasguard/internal/clock"
	"gasguard/internal/config"
	"gasguard/internal/domain"
	"gasguard/internal/repository"
	"gasguard/internal/service"
)

// Handler 为作业处理器，payload 为作业登记时的 JSON。
type Handler func(ctx context.Context, payload string) error

// Scheduler 为作业调度器。
type Scheduler struct {
	env      *service.Env
	handlers map[string]Handler
	log      *slog.Logger
	cfg      config.Config
	clk      clock.Clock

	mu     sync.Mutex
	stopCh chan struct{}
	doneCh chan struct{}
}

// NewScheduler 构造调度器并注册五类作业处理器。
func NewScheduler(env *service.Env) *Scheduler {
	s := &Scheduler{
		env:      env,
		handlers: map[string]Handler{},
		log:      env.Log,
		cfg:      env.Cfg,
		clk:      env.Clock,
		stopCh:   make(chan struct{}),
		doneCh:   make(chan struct{}),
	}
	s.Register(domain.JobTypeConstructionDueSoon, s.handleConstructionDueSoon)
	s.Register(domain.JobTypeMonitorTimeoutScan, s.handleMonitorTimeoutScan)
	s.Register(domain.JobTypeIncidentEscalate, s.handleIncidentEscalateScan)
	s.Register(domain.JobTypeOutageWindowScan, s.handleOutageWindowScan)
	return s
}

// Register 注册作业处理器。
func (s *Scheduler) Register(jobType string, h Handler) {
	s.handlers[jobType] = h
}

// Recover 重启恢复：遗留 running 作业重置 pending，并补齐扫描类作业种子。
func (s *Scheduler) Recover(ctx context.Context) error {
	repo := repository.NewJobRepo(s.env.DB)
	n, err := repo.ResetRunning(ctx, s.clk.Now())
	if err != nil {
		return err
	}
	if n > 0 {
		s.log.Warn("jobs: 恢复遗留 running 作业", "count", n)
	}
	seeds := []struct {
		typ      string
		interval time.Duration
	}{
		{domain.JobTypeMonitorTimeoutScan, s.cfg.MonitorScanInterval},
		{domain.JobTypeIncidentEscalate, s.cfg.EscalateScanInterval},
		{domain.JobTypeOutageWindowScan, s.cfg.OutageScanInterval},
	}
	for _, seed := range seeds {
		exists, err := repo.HasPendingOfType(ctx, seed.typ)
		if err != nil {
			return err
		}
		if !exists {
			if _, err := repo.Enqueue(ctx, seed.typ, "{}", s.clk.Now(), s.cfg.JobMaxAttempts, s.clk.Now()); err != nil {
				return err
			}
			s.log.Info("jobs: 播种扫描作业", "type", seed.typ)
		}
	}
	return nil
}

// Run 启动调度循环，直到 Stop 被调用。
func (s *Scheduler) Run(ctx context.Context) {
	defer close(s.doneCh)
	ticker := time.NewTicker(s.cfg.JobPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.tick(ctx)
		}
	}
}

// Stop 停止调度循环并等待退出。
func (s *Scheduler) Stop() {
	s.mu.Lock()
	select {
	case <-s.stopCh:
	default:
		close(s.stopCh)
	}
	s.mu.Unlock()
	<-s.doneCh
}

// TickOnce 手动执行一轮调度（测试用）。
func (s *Scheduler) TickOnce(ctx context.Context) {
	s.tick(ctx)
}

func (s *Scheduler) tick(ctx context.Context) {
	repo := repository.NewJobRepo(s.env.DB)
	claimed, err := repo.ClaimDue(ctx, s.clk.Now(), 20)
	if err != nil {
		s.log.Error("jobs: 认领作业失败", "err", err)
		return
	}
	for _, j := range claimed {
		s.execute(ctx, j)
	}
}

func (s *Scheduler) execute(ctx context.Context, j *domain.Job) {
	repo := repository.NewJobRepo(s.env.DB)
	h, ok := s.handlers[j.JobType]
	if !ok {
		_ = repo.Fail(ctx, j, "未注册的作业类型: "+j.JobType, s.cfg.JobRetryBackoff, s.clk.Now())
		return
	}
	if err := h(ctx, j.Payload); err != nil {
		s.log.Warn("jobs: 作业执行失败", "id", j.ID, "type", j.JobType, "attempt", j.Attempts, "err", err)
		backoff := s.cfg.JobRetryBackoff * time.Duration(j.Attempts)
		if err := repo.Fail(ctx, j, err.Error(), backoff, s.clk.Now()); err != nil {
			s.log.Error("jobs: 标记失败出错", "id", j.ID, "err", err)
		}
		return
	}
	if err := repo.Complete(ctx, j.ID, s.clk.Now()); err != nil {
		s.log.Error("jobs: 标记完成出错", "id", j.ID, "err", err)
	}
	s.log.Info("jobs: 作业完成", "id", j.ID, "type", j.JobType)
}
