// Package config 负责从环境变量加载服务配置。
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config 为服务运行所需的全部配置。
type Config struct {
	// Port 为 HTTP 监听端口，来自 PORT，默认 8080。
	Port int
	// DBPath 为 SQLite 文件路径，来自 DB_PATH，必填且禁止使用内存库。
	DBPath string
	// JobPollInterval 为后台作业轮询间隔。
	JobPollInterval time.Duration
	// JobMaxAttempts 为作业最大尝试次数（含首次）。
	JobMaxAttempts int
	// JobRetryBackoff 为作业失败重试基础退避时长（按次数线性放大）。
	JobRetryBackoff time.Duration
	// DueSoonLead 为施工临期提醒提前量（在开工前该时长触发提醒作业）。
	DueSoonLead time.Duration
	// MonitorScanInterval 为监测超时扫描周期。
	MonitorScanInterval time.Duration
	// MonitorTimeout 为监测点允许的最大无上报时长，超过即生成监测超时异常。
	MonitorTimeout time.Duration
	// MonitorLateAfter 为气体检测迟到阈值：接收时间与测量时间差超过该值标记迟到。
	MonitorLateAfter time.Duration
	// EscalateScanInterval 为异常升级扫描周期。
	EscalateScanInterval time.Duration
	// EscalateAfter 为异常待处理超过该时长后自动升级。
	EscalateAfter time.Duration
	// OutageScanInterval 为停气窗口扫描周期（到点开工/结束）。
	OutageScanInterval time.Duration
	// GasWarnPPM 为气体浓度预警阈值。
	GasWarnPPM float64
	// GasAlarmPPM 为气体浓度报警阈值。
	GasAlarmPPM float64
	// ShutdownTimeout 为优雅关闭等待时长。
	ShutdownTimeout time.Duration
}

// Load 从环境变量读取配置并做合法性校验。
func Load() (Config, error) {
	cfg := Config{
		Port:                 envInt("PORT", 8080),
		DBPath:               strings.TrimSpace(os.Getenv("DB_PATH")),
		JobPollInterval:      envDuration("GASGUARD_JOB_POLL_INTERVAL", time.Second),
		JobMaxAttempts:       envInt("GASGUARD_JOB_MAX_ATTEMPTS", 5),
		JobRetryBackoff:      envDuration("GASGUARD_JOB_RETRY_BACKOFF", 2*time.Second),
		DueSoonLead:          envDuration("GASGUARD_DUE_SOON_LEAD", 24*time.Hour),
		MonitorScanInterval:  envDuration("GASGUARD_MONITOR_SCAN_INTERVAL", 30*time.Second),
		MonitorTimeout:       envDuration("GASGUARD_MONITOR_TIMEOUT", 30*time.Minute),
		MonitorLateAfter:     envDuration("GASGUARD_MONITOR_LATE_AFTER", 10*time.Minute),
		EscalateScanInterval: envDuration("GASGUARD_ESCALATE_SCAN_INTERVAL", time.Minute),
		EscalateAfter:        envDuration("GASGUARD_ESCALATE_AFTER", time.Hour),
		OutageScanInterval:   envDuration("GASGUARD_OUTAGE_SCAN_INTERVAL", 10*time.Second),
		GasWarnPPM:           envFloat("GASGUARD_GAS_WARN_PPM", 100),
		GasAlarmPPM:          envFloat("GASGUARD_GAS_ALARM_PPM", 500),
		ShutdownTimeout:      envDuration("GASGUARD_SHUTDOWN_TIMEOUT", 5*time.Second),
	}
	if cfg.DBPath == "" {
		return Config{}, fmt.Errorf("config: DB_PATH 不能为空，且必须使用文件型 SQLite 路径")
	}
	if cfg.DBPath == ":memory:" || strings.Contains(cfg.DBPath, "mode=memory") {
		return Config{}, fmt.Errorf("config: DB_PATH 不允许使用内存数据库（:memory:），必须持久化到文件")
	}
	if cfg.Port <= 0 || cfg.Port > 65535 {
		return Config{}, fmt.Errorf("config: PORT 非法: %d", cfg.Port)
	}
	if cfg.JobMaxAttempts < 1 {
		return Config{}, fmt.Errorf("config: GASGUARD_JOB_MAX_ATTEMPTS 必须 >= 1")
	}
	if cfg.GasAlarmPPM <= cfg.GasWarnPPM {
		return Config{}, fmt.Errorf("config: 报警阈值必须大于预警阈值")
	}
	return cfg, nil
}

func envInt(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func envFloat(key string, def float64) float64 {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return def
	}
	return f
}

func envDuration(key string, def time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}
