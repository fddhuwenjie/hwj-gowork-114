// Command server 为城市燃气管网第三方施工保护与恢复供气服务入口。
// 读取 PORT 与 DB_PATH 环境变量，持久化到真实 SQLite 文件。
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"gasguard/internal/api"
	"gasguard/internal/clock"
	"gasguard/internal/config"
	"gasguard/internal/jobs"
	"gasguard/internal/logging"
	"gasguard/internal/service"
	"gasguard/internal/store"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "server: "+err.Error())
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := logging.New(os.Stdout, os.Getenv("LOG_LEVEL"))

	db, err := store.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer db.Close()

	ctx := context.Background()
	if err := store.Migrate(ctx, db); err != nil {
		return err
	}

	env := service.NewEnv(db, clock.Real{}, log, cfg)

	// 后台作业：重启恢复后启动调度循环
	scheduler := jobs.NewScheduler(env)
	if err := scheduler.Recover(ctx); err != nil {
		return fmt.Errorf("作业恢复失败: %w", err)
	}
	jobCtx, cancelJobs := context.WithCancel(ctx)
	go scheduler.Run(jobCtx)

	server := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           api.NewServer(env).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("server: 启动", "port", cfg.Port, "db", cfg.DBPath)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-sigCh:
		log.Info("server: 收到退出信号，开始优雅关闭", "signal", sig.String())
	case err := <-errCh:
		if err != nil {
			cancelJobs()
			scheduler.Stop()
			return err
		}
	}

	shutdownCtx, cancel := context.WithTimeout(ctx, cfg.ShutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Error("server: HTTP 关闭异常", "err", err)
	}
	cancelJobs()
	scheduler.Stop()
	log.Info("server: 已停止")
	return nil
}
