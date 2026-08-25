# HTTP JSON 接口契约

## 通用约定

- 请求/响应均为 `application/json; charset=utf-8`。
- 操作人通过请求头 `X-Actor` 传入，缺省为 `system`。
- 统一错误结构：`{"error": {"code": "...", "message": "...", "details": {...}?}}`。
- 错误码与 HTTP 状态：`VALIDATION`(400)、`NOT_FOUND`(404)、`CONFLICT`(409，含状态冲突/乐观锁冲突/业务冲突)、`IDEMPOTENT_REPLAY`(200 重复确认返回首次结果并带 `"duplicated": true`)、`INTERNAL`(500)。
- 稳定分页：查询参数 `cursor`（上一页最后一条 id）与 `limit`（默认 20，最大 100）；响应 `{"items": [...], "next_cursor": 123, "has_more": true}`，按 id 升序。
- 所有更新接口必须携带 `version` 字段做乐观锁校验。

## 健康检查

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/healthz` | 返回 `{"status":"ok","time":"..."}` 并探测数据库 |

## 管网设施

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/v1/segments` | 新建管段 |
| GET | `/api/v1/segments` | 分页查询（`status`、`region` 过滤） |
| GET | `/api/v1/segments/{id}` | 详情 |
| PUT | `/api/v1/segments/{id}` | 更新（乐观锁） |
| POST | `/api/v1/segments/{id}/status` | 状态流转（写快照） |
| POST/GET/PUT | `/api/v1/valves[/{id}]`、`/api/v1/valves/{id}/status` | 阀门同上 |
| POST/GET/PUT | `/api/v1/stations[/{id}]`、`/api/v1/stations/{id}/status` | 调压站同上 |
| POST/GET/PUT | `/api/v1/archives[/{id}]` | 管线档案（`?segment_id=` 过滤） |

## 施工项目与影响范围

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/v1/projects` | 创建草稿 |
| GET | `/api/v1/projects`、`/api/v1/projects/{id}` | 分页/详情（`status` 过滤） |
| POST | `/api/v1/projects/{id}/file` | 提交备案 |
| POST | `/api/v1/projects/{id}/impact/compute` | 计算影响区段（落库为未冻结） |
| GET | `/api/v1/projects/{id}/impact` | 查询影响区段 |
| POST | `/api/v1/projects/{id}/approve` | 审批：body `{rule_version_id, risk_level}`，冻结影响/方案/风险/监测规则并实例化保护措施、登记施工临期作业 |
| POST | `/api/v1/projects/{id}/cancel` | 取消 |
| POST | `/api/v1/projects/{id}/excavation/confirm` | 开挖确认，body `{idem_key}`（幂等） |
| POST | `/api/v1/projects/{id}/repair/start` | 进入修复中 |
| POST | `/api/v1/projects/{id}/repair/complete` | 修复完成进入试压中 |
| POST | `/api/v1/projects/{id}/valve-reset` | 阀门复位校验与登记 |
| POST | `/api/v1/projects/{id}/close` | 关闭项目 |
| GET | `/api/v1/projects/{id}/measures` | 保护措施项列表 |
| POST | `/api/v1/projects/{id}/measures/{mid}/done` | 标记措施完成 |

## 保护方案

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/v1/protection-plans` | 新建方案 |
| GET | `/api/v1/protection-plans`、`/api/v1/protection-plans/{id}` | 分页/详情 |
| POST | `/api/v1/protection-plans/{id}/versions` | 新建规则版本 `{measures: [...]}` |
| GET | `/api/v1/protection-plans/{id}/versions` | 版本列表 |
| POST | `/api/v1/rule-versions/{id}/activate` | 启用版本（同事务退役旧版本、置方案为 active） |

## 现场交底

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/v1/briefings` | 创建交底 `{project_id, briefed_by, content}` |
| POST | `/api/v1/briefings/{id}/confirm` | 幂等确认 `{idem_key, confirmed_by}`，项目 approved→briefed |

## 停气窗口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/v1/outage-windows` | 计划窗口（相邻冲突检测，冲突返回 409 及冲突明细） |
| GET | `/api/v1/outage-windows` | 分页（`project_id`、`segment_id`、`status` 过滤） |
| POST | `/api/v1/outage-windows/{id}/confirm` | 确认（与项目保护方案启用同一事务） |
| POST | `/api/v1/outage-windows/{id}/end` | 手工结束 |
| POST | `/api/v1/outage-windows/{id}/cancel` | 取消 |

## 监测与气体检测

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/v1/monitor-points` | 新建监测点（生效区间必须覆盖施工工期） |
| GET | `/api/v1/monitor-points` | 分页（`project_id`、`status` 过滤） |
| POST | `/api/v1/monitor-points/{id}/seal` | 封存（与异常生成同一事务） |
| POST | `/api/v1/gas-readings` | 上报读数 `{point_id, gas_ppm, oxygen_pct, measured_at, idem_key?}`；自动判级、迟到标记、报警自动生成异常 |
| GET | `/api/v1/gas-readings` | 分页（`point_id`、`project_id`、`status` 过滤） |

## 异常事件

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/v1/incidents` | 人工上报 |
| GET | `/api/v1/incidents` | 分页（`project_id`、`status`、`incident_type` 过滤） |
| POST | `/api/v1/incidents/{id}/handle` | 处置 `{action: start/resolve/close, resolution?}` |
| POST | `/api/v1/incidents/{id}/escalate` | 人工升级 |

## 试压与复气

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/v1/pressure-tests` | 登记试压 `{project_id, segment_ids, test_pressure_mpa, duration_min, medium, tested_by, tested_at, result}` |
| GET | `/api/v1/pressure-tests` | 分页（`project_id`） |
| POST | `/api/v1/pressure-tests/{id}/review` | 复核 `{conclusion: pass/fail, review_note}`；覆盖达成时同事务推进项目进入复气复核 |
| POST | `/api/v1/restore-permits` | 申请 `{project_id, applicant}`（前置条件校验，状态 reviewing） |
| GET | `/api/v1/restore-permits/{id}` | 详情 |
| POST | `/api/v1/restore-permits/{id}/review` | 复核 `{reviewer, approve, review_note}`（复核人≠申请人） |
| POST | `/api/v1/restore-permits/{id}/issue` | 签发（同事务置项目已复气并写快照） |

## 专题查询

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/v1/queries/impact-conflicts?project_id=` | 施工影响冲突：影响区段交集 + 停气窗口时间冲突 |
| GET | `/api/v1/queries/gas-trend?point_id=&from=&to=` | 异常气体趋势：序列、最大值、各级数量、未冲销报警数 |
| GET | `/api/v1/queries/protection-gaps?project_id=` | 保护措施缺口（必需措施未完成的项目及明细） |
| GET | `/api/v1/queries/pending-pressure-segments?project_id=` | 待试压区段（损伤管段减去已复核通过试压覆盖） |
| GET | `/api/v1/queries/restore-preconditions?project_id=` | 复气前置条件逐项检查结果 |

## 留痕与作业

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/v1/snapshots?entity_type=&entity_id=` | 状态快照分页 |
| GET | `/api/v1/audit?entity_type=&entity_id=` | 审计分页 |
| GET | `/api/v1/jobs?status=` | 后台作业分页 |

## Web 页面

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/` | 单页应用（施工审批 / 停气窗口 / 监测异常 / 复气风险 四个视图） |
| GET | `/static/app.js`、`/static/app.css` | 静态资源 |
