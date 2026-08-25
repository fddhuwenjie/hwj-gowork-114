# 本质评测环境说明

## 项目

- 项目编号：`hwj-gowork-114`
- 项目名称：城市燃气管网第三方施工保护与恢复供气服务
- 项目说明：基于 Go HTTP JSON 与 SQLite 文件持久化，管理燃气管段、施工影响、停气保护、监测异常、修复试压和复气许可。

## 固定环境

- Go toolchain：`go1.26.5`
- go.mod language version：`go 1.21`
- GOTOOLCHAIN：`local`
- 支持平台：`linux/amd64`、`linux/arm64`
- Docker 基础镜像：`golang:1.26.5-bookworm`
- Docker manifest：`golang@sha256:53eeac89074db483fdf0ab3be1df32bf6e47562263d2d0d6baa7f26acb4957dd`

## 构建

评测镜像使用仓库内固定的 `benzhi.Dockerfile`，并通过 `build_benzhi_docker.sh` 构建：

```bash
./build_benzhi_docker.sh hwj-gowork-114:benzhi-amd64 linux/amd64
./build_benzhi_docker.sh hwj-gowork-114:benzhi-arm64 linux/arm64
```

## 运行

```bash
docker run --rm -it --network none hwj-gowork-114:benzhi-amd64 bash
```

## 容器内验证

```bash
go version
go env GOTOOLCHAIN GOPROXY GOMODCACHE GOCACHE
go test ./...
go vet ./...
go build ./...
```

# 项目文档

## 功能总览

- **管网建档**：管段 / 阀门 / 调压站 / 地下管线档案的建档、查询与状态管理（状态变更写快照）。
- **施工全链路**：备案 → 影响区段计算（几何距离 + 影响等级）→ 审批冻结（影响管段 / 保护方案 / 风险等级 / 监测规则版本）→ 停气计划（相邻冲突检测）→ 现场交底（幂等确认）→ 监测采集（判级 / 迟到标记 / 报警自动生成异常）→ 开挖确认（幂等）→ 异常处置与升级 → 修复试压（覆盖校验）→ 阀门复位 → 复气复核（申请人≠复核人）→ 许可签发 → 关闭。
- **硬约束**：气体检测异常或保护措施缺失不得复气；试压必须覆盖全部受损区段；迟到监测数据不得覆盖已签发许可；更新全部使用乐观锁；现场确认使用幂等键。
- **后台作业**：施工临期提醒、监测超时扫描、异常超时升级、停气窗口到点开工/结束、失败作业退避重试，全部作业持久化，进程重启自动恢复。
- **专题查询**：施工影响冲突、异常气体趋势、保护措施缺口、待试压区段、复气前置条件。
- **Web 页面**：同源托管的单页应用（施工审批 / 停气窗口 / 监测异常 / 复气风险查询）。

## 设计文档

- `docs/01-domain.md`：领域说明与关键业务规则
- `docs/02-state-transitions.md`：全部状态转换表
- `docs/03-data-model.md`：数据模型
- `docs/04-api-contract.md`：HTTP JSON 接口契约
- `docs/05-deployment.md`：部署说明
- `docs/06-examples.md`：接口调用示例

## 快速开始

```bash
export GOTOOLCHAIN=local

# 运行（依赖已 vendor，无需网络）
PORT=8080 DB_PATH=./data/gasguard.db go run ./cmd/server

# 健康检查
curl http://localhost:8080/healthz

# 打开 Web 页面
open http://localhost:8080/
```

## 环境变量

| 变量 | 默认 | 说明 |
| --- | --- | --- |
| `PORT` | `8080` | HTTP 监听端口 |
| `DB_PATH` | （必填） | SQLite 文件路径，禁止 `:memory:` |
| `LOG_LEVEL` | `info` | 日志级别（debug/info/warn/error） |
| `GASGUARD_JOB_POLL_INTERVAL` | `1s` | 作业轮询间隔 |
| `GASGUARD_JOB_MAX_ATTEMPTS` | `5` | 作业最大尝试次数 |
| `GASGUARD_JOB_RETRY_BACKOFF` | `2s` | 失败重试基础退避 |
| `GASGUARD_DUE_SOON_LEAD` | `24h` | 施工临期提醒提前量 |
| `GASGUARD_MONITOR_TIMEOUT` | `30m` | 监测无上报超时阈值 |
| `GASGUARD_MONITOR_LATE_AFTER` | `10m` | 监测数据迟到阈值 |
| `GASGUARD_MONITOR_SCAN_INTERVAL` | `30s` | 监测超时扫描周期 |
| `GASGUARD_ESCALATE_AFTER` | `1h` | 异常待处理升级阈值 |
| `GASGUARD_ESCALATE_SCAN_INTERVAL` | `1m` | 异常升级扫描周期 |
| `GASGUARD_OUTAGE_SCAN_INTERVAL` | `10s` | 停气窗口扫描周期 |
| `GASGUARD_GAS_WARN_PPM` | `100` | 气体浓度预警阈值 |
| `GASGUARD_GAS_ALARM_PPM` | `500` | 气体浓度报警阈值 |
| `GASGUARD_SHUTDOWN_TIMEOUT` | `5s` | 优雅关闭等待时长 |

## 测试与构建

```bash
export GOTOOLCHAIN=local
go test ./...   # 全部测试使用真实临时 SQLite 文件
go vet ./...
go build ./...
```

## Docker

```bash
# 双架构构建（Dockerfile 与 benzhi.Dockerfile 逐字一致）
./build_docker.sh gasguard:amd64 linux/amd64
./build_docker.sh gasguard:arm64 linux/arm64

# 运行
docker run --rm -e PORT=8080 -e DB_PATH=/data/gasguard.db -p 8080:8080 gasguard:amd64
```

## 代码结构

```
cmd/server            服务入口（配置加载、优雅关闭、作业恢复）
internal/config       环境变量配置与校验
internal/clock        可注入时钟（真实/测试）
internal/logging      slog 结构化日志
internal/httpx        统一错误、响应、路由、分页、中间件
internal/domain       实体、枚举、状态机、影响计算与趋势分析
internal/store        SQLite 打开、迁移、事务封装
internal/repository   18 个实体的持久化实现
internal/audit        审计记录器
internal/service      全部业务规则与流程编排
internal/jobs         持久化作业调度与五类处理器
internal/api          HTTP 接口层与同源静态页面
internal/testutil     测试辅助（真实临时 SQLite 文件）
docs                  中文领域/状态/模型/契约/部署/示例文档
```
