# 数据模型（SQLite）

所有表主键为自增整数；时间统一为 RFC3339Nano UTC 文本；带 `version` 的表使用乐观锁（更新条件 `id=? AND version=?`，成功则 version+1）。

## 管网设施

### pipe_segment 管网区段
| 列 | 类型 | 说明 |
| --- | --- | --- |
| id | INTEGER PK | — |
| code | TEXT UNIQUE | 管段编号 |
| name | TEXT | 名称 |
| material | TEXT | 材质（steel/PE） |
| diameter_mm | INTEGER | 管径 |
| pressure_level | TEXT | 压力级制（low/medium/high） |
| status | TEXT | in_service/suspended/retired |
| region | TEXT | 行政区 |
| start_lng/start_lat/end_lng/end_lat | REAL | 起止坐标 |
| length_m / buried_depth_m | REAL | 长度/埋深 |
| version | INTEGER | 乐观锁 |
| created_at / updated_at | TEXT | — |

### valve 阀门
id、code UNIQUE、segment_id FK、adjacent_segment_id（阀门另一侧相邻管段，可空，用于停气相邻冲突）、name、valve_type、status(open/closed/maintenance)、position_desc、version、时间戳。

### regulator_station 调压站
id、code UNIQUE、name、inlet_pressure、outlet_pressure、status(running/standby/maintenance)、address、version、时间戳。

### pipeline_archive 地下管线档案
id、archive_no UNIQUE、segment_id FK、survey_date、drawing_ref、depth_profile、notes、created_by、version、时间戳。

## 施工管理

### construction_project 施工项目
id、code UNIQUE、name、contractor、address、lng/lat、radius_m、risk_level(low/medium/high/critical)、status（见状态转换表）、start_at/end_at、protection_plan_id、rule_version_id、impact_frozen(0/1)、due_notified(0/1)、valve_reset_by/valve_reset_at、version、时间戳。

### impact_scope 影响范围
id、project_id FK、segment_id FK、distance_m、impact_level(low/medium/high)、frozen(0/1)、created_at。UNIQUE(project_id, segment_id)。

### protection_plan 保护方案
id、code UNIQUE、name、description、status(draft/active/retired)、version、时间戳。

### protection_rule_version 保护规则版本
id、plan_id FK、version_no、measures_json（措施名称数组）、status(draft/active/retired)、activated_at、version、时间戳。UNIQUE(plan_id, version_no)。

### project_protection_measure 项目保护措施项
id、project_id FK、name、required(0/1)、done(0/1)、done_by、done_at、created_at。UNIQUE(project_id, name)。

### monitor_point 监测点
id、code UNIQUE、project_id FK、segment_id FK、point_type(gas/displacement)、location_desc、status(active/sealed/disabled)、effective_from/effective_to、version、时间戳。

### gas_reading 气体检测
id、point_id FK、project_id FK、gas_ppm REAL、oxygen_pct REAL、status(normal/warning/alarm)、measured_at、received_at、is_late(0/1)、idem_key TEXT UNIQUE（可空）、created_at。

### outage_window 停气窗口
id、project_id FK、segment_id FK、planned_start/planned_end、actual_start/actual_end、status(planned/confirmed/active/ended/cancelled)、approved_by、version、时间戳。

### site_briefing 现场交底
id、project_id FK、briefed_by、content、status(drafted/confirmed)、confirmed_by、confirm_idem_key TEXT UNIQUE（可空）、confirmed_at、created_at。

### incident 异常事件
id、project_id FK、monitor_point_id（可空）、segment_id（可空）、incident_type(gas_alarm/monitor_timeout/protection_missing/pipeline_damage/manual)、level(minor/major/critical)、status(open/processing/resolved/closed)、description、occurred_at、escalated(0/1)、resolved_by/resolved_at/resolution、version、时间戳。

### pressure_test 试压记录
id、project_id FK、segment_ids_json（覆盖管段数组）、test_pressure_mpa、duration_min、medium、result(pending/pass/fail)、tested_by、tested_at、status(pending/passed/failed)、reviewed_by、reviewed_at、review_note、version、时间戳。

### restore_permit 恢复供气许可
id、project_id FK、applicant、reviewer、status(reviewing/approved/rejected/issued)、preconditions_json（复核时快照）、review_note、reviewed_at、issued_by、issued_at、version、时间戳。

## 留痕与作业

### state_snapshot 状态快照
id、entity_type、entity_id、project_id（可空）、trigger、snapshot_json、taken_at。索引(entity_type, entity_id, id)。

### audit_log 审计日志
id、actor、action、entity_type、entity_id、detail_json、created_at。索引(entity_type, entity_id, id)。

### idempotency_key 幂等键
id、scope、idem_key、entity_type、entity_id、response_json、created_at。UNIQUE(scope, idem_key)。

### job 后台作业
id、job_type、payload_json、run_at、status(pending/running/done/failed/dead)、attempts、max_attempts、last_error、created_at、updated_at。索引(status, run_at)。
