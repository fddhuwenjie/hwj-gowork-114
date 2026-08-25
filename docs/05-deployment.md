# 部署说明

## 1. 运行形态

服务为**单进程** Go HTTP JSON 服务，内嵌 SQLite（WAL 模式）持久化到 `DB_PATH` 指定的文件，无外部中间件依赖，可在无网络环境运行。

## 2. 本地部署

```bash
export GOTOOLCHAIN=local
go build -o bin/gasguard ./cmd/server
mkdir -p /var/lib/gasguard
PORT=8080 DB_PATH=/var/lib/gasguard/gasguard.db ./bin/gasguard
```

systemd 单元示例：

```ini
[Unit]
Description=城市燃气管网第三方施工保护与恢复供气服务
After=network.target

[Service]
Environment=PORT=8080
Environment=DB_PATH=/var/lib/gasguard/gasguard.db
Environment=LOG_LEVEL=info
ExecStart=/usr/local/bin/gasguard
Restart=on-failure
RestartSec=3

[Install]
WantedBy=multi-user.target
```

服务收到 SIGTERM/SIGINT 后进入优雅关闭：停止接收新请求、等待在途请求完成（最长 `GASGUARD_SHUTDOWN_TIMEOUT`）、停止作业调度循环、关闭数据库。

## 3. Docker 部署

仓库提供两份**逐字一致**的 Dockerfile：

- `Dockerfile`：常规构建（配套 `build_docker.sh`）
- `benzhi.Dockerfile`：本质评测环境固定构建（配套 `build_benzhi_docker.sh`）

基础镜像固定为 `golang@sha256:53eeac89074db483fdf0ab3be1df32bf6e47562263d2d0d6baa7f26acb4957dd`（golang:1.26.5-bookworm），`GOTOOLCHAIN=local`，支持 `linux/amd64` 与 `linux/arm64` 双架构。

```bash
# 双架构构建
./build_docker.sh gasguard:amd64 linux/amd64
./build_docker.sh gasguard:arm64 linux/arm64

# 本质评测镜像
./build_benzhi_docker.sh hwj-gowork-114:benzhi-amd64 linux/amd64
./build_benzhi_docker.sh hwj-gowork-114:benzhi-arm64 linux/arm64
```

依赖已全部 vendor 进仓库，`go mod download` 在无网络时为空操作，构建与容器内 `go test ./...` 均不依赖外网。

## 4. 数据持久化与备份

- 数据文件：`DB_PATH` 指定的 `.db` 文件及同目录 `-wal` / `-shm` 文件。
- 备份：停机复制或使用 `sqlite3 DB_PATH ".backup backup.db"`。
- 重启恢复：进程重启后自动执行未完成的持久化作业（遗留 running 作业重置为 pending，扫描类作业自动补种）。

## 5. 容器内验收

```bash
docker run --rm -it --network none hwj-gowork-114:benzhi-amd64 bash
go version            # go1.26.5
go env GOTOOLCHAIN    # local
go test ./...
go vet ./...
go build ./...
```
