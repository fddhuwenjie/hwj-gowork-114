# 接口调用示例

以下示例假设服务运行于 `http://localhost:8080`，操作人通过 `X-Actor` 头传递。

## 1. 管网建档

```bash
# 新建管段
curl -X POST localhost:8080/api/v1/segments -H 'X-Actor: 张三' -d '{
  "code": "SEG-001", "name": "人民路中压段", "material": "steel",
  "diameter_mm": 300, "pressure_level": "medium", "region": "浦东",
  "start_lng": 120.999, "start_lat": 30.999, "end_lng": 121.001, "end_lat": 31.001,
  "length_m": 250, "buried_depth_m": 1.2
}'

# 新建阀门（挂接管段 1，相邻管段 2）
curl -X POST localhost:8080/api/v1/valves -H 'X-Actor: 张三' -d '{
  "code": "V-001", "segment_id": 1, "adjacent_segment_id": 2, "name": "人民路1号阀"
}'

# 新建地下管线档案
curl -X POST localhost:8080/api/v1/archives -H 'X-Actor: 张三' -d '{
  "archive_no": "DA-2026-001", "segment_id": 1, "survey_date": "2026-01-10",
  "drawing_ref": "GH-1102", "depth_profile": "0+000:1.2;0+125:1.3", "notes": "穿越人行道"
}'
```

## 2. 施工备案与审批冻结

```bash
# 创建施工项目草稿
curl -X POST localhost:8080/api/v1/projects -H 'X-Actor: 李四' -d '{
  "code": "PRJ-001", "name": "道路改造开挖", "contractor": "市政一建",
  "address": "人民路100号", "lng": 121.0, "lat": 31.0, "radius_m": 200,
  "risk_level": "high",
  "start_at": "2026-03-01T01:00:00Z", "end_at": "2026-03-05T09:00:00Z"
}'

# 提交备案（携带版本号）
curl -X POST localhost:8080/api/v1/projects/1/file -H 'X-Actor: 李四' -d '{"version": 1}'

# 计算影响区段
curl -X POST localhost:8080/api/v1/projects/1/impact/compute -H 'X-Actor: 李四'

# 创建保护方案与规则版本并启用
curl -X POST localhost:8080/api/v1/protection-plans -H 'X-Actor: 王五' -d '{
  "code": "PP-STD", "name": "标准第三方施工保护方案"
}'
curl -X POST localhost:8080/api/v1/protection-plans/1/versions -H 'X-Actor: 王五' -d '{
  "measures": ["硬隔离围挡", "人工旁站监护", "探管复测"]
}'
curl -X POST localhost:8080/api/v1/rule-versions/1/activate -H 'X-Actor: 王五'

# 审批：冻结影响管段/方案/风险等级/监测规则（版本号以项目详情为准）
curl -X POST localhost:8080/api/v1/projects/1/approve -H 'X-Actor: 王五' -d '{
  "version": 2, "rule_version_id": 1, "risk_level": "high"
}'
```

## 3. 停气窗口（相邻冲突检测）

```bash
# 计划窗口（若与同管段或阀门相邻管段的窗口重叠，返回 409 及冲突明细）
curl -X POST localhost:8080/api/v1/outage-windows -H 'X-Actor: 赵六' -d '{
  "project_id": 1, "segment_id": 1,
  "planned_start": "2026-03-02T01:00:00Z", "planned_end": "2026-03-02T05:00:00Z"
}'

# 确认（与保护方案启用同一事务）
curl -X POST localhost:8080/api/v1/outage-windows/1/confirm -H 'X-Actor: 赵六' -d '{"version": 1}'
```

## 4. 现场交底与开挖（幂等确认）

```bash
curl -X POST localhost:8080/api/v1/briefings -H 'X-Actor: 李四' -d '{
  "project_id": 1, "briefed_by": "李四", "content": "管线位置与保护要求交底"
}'
curl -X POST localhost:8080/api/v1/briefings/1/confirm -H 'X-Actor: 李四' -d '{
  "idem_key": "brief-20260301-001", "confirmed_by": "施工方代表", "project_version": 3
}'

# 重复提交同一幂等键 → 200 且 duplicated=true，不重复流转
curl -X POST localhost:8080/api/v1/projects/1/excavation/confirm -H 'X-Actor: 李四' -d '{
  "version": 4, "idem_key": "exc-20260301-001"
}'
```

## 5. 监测采集

```bash
# 布设监测点（生效区间须覆盖施工工期）
curl -X POST localhost:8080/api/v1/monitor-points -H 'X-Actor: 张三' -d '{
  "code": "MP-001", "project_id": 1, "segment_id": 1, "point_type": "gas",
  "effective_from": "2026-02-28T00:00:00Z", "effective_to": "2026-03-06T00:00:00Z"
}'

# 上报读数（判级/迟到自动完成；报警自动生成异常）
curl -X POST localhost:8080/api/v1/gas-readings -H 'X-Actor: 采集器' -d '{
  "point_id": 1, "gas_ppm": 620, "oxygen_pct": 20.8,
  "measured_at": "2026-03-02T02:00:00Z", "idem_key": "rd-0001"
}'
```

## 6. 异常处置、修复试压与复气

```bash
# 上报管线损伤异常
curl -X POST localhost:8080/api/v1/incidents -H 'X-Actor: 李四' -d '{
  "project_id": 1, "segment_id": 1, "incident_type": "pipeline_damage",
  "level": "major", "description": "开挖碰伤管段防腐层"
}'
curl -X POST localhost:8080/api/v1/incidents/1/handle -H 'X-Actor: 赵六' -d '{
  "version": 1, "action": "resolve", "resolution": "已打磨修补并检测合格"
}'

# 修复 → 试压 → 复核（覆盖受损管段后同事务推进复气复核）
curl -X POST localhost:8080/api/v1/projects/1/repair/start -H 'X-Actor: 赵六' -d '{"version": 5}'
curl -X POST localhost:8080/api/v1/projects/1/repair/complete -H 'X-Actor: 赵六' -d '{"version": 6}'
curl -X POST localhost:8080/api/v1/pressure-tests -H 'X-Actor: 试压员' -d '{
  "project_id": 1, "segment_ids": [1], "test_pressure_mpa": 0.6,
  "duration_min": 30, "medium": "air", "result": "pass",
  "tested_by": "试压员甲", "tested_at": "2026-03-03T06:00:00Z"
}'
curl -X POST localhost:8080/api/v1/pressure-tests/1/review -H 'X-Actor: 复核员' -d '{
  "version": 1, "conclusion": "pass", "review_note": "压力曲线平稳"
}'

# 阀门复位 + 完成保护措施
curl -X POST localhost:8080/api/v1/projects/1/valve-reset -H 'X-Actor: 赵六' -d '{"version": 8}'
curl -X POST localhost:8080/api/v1/projects/1/measures/1/done -H 'X-Actor: 李四'

# 复气申请 → 复核（复核人必须不同于申请人）→ 签发
curl -X POST localhost:8080/api/v1/restore-permits -H 'X-Actor: 申请人甲' -d '{
  "project_id": 1, "applicant": "申请人甲"
}'
curl -X POST localhost:8080/api/v1/restore-permits/1/review -H 'X-Actor: 复核人乙' -d '{
  "version": 1, "reviewer": "复核人乙", "approve": true, "review_note": "同意复气"
}'
curl -X POST localhost:8080/api/v1/restore-permits/1/issue -H 'X-Actor: 调度员' -d '{"version": 2}'
```

## 7. 专题查询

```bash
curl 'localhost:8080/api/v1/queries/impact-conflicts?project_id=1'
curl 'localhost:8080/api/v1/queries/gas-trend?point_id=1&from=2026-03-01T00:00:00Z&to=2026-03-06T00:00:00Z'
curl 'localhost:8080/api/v1/queries/protection-gaps'
curl 'localhost:8080/api/v1/queries/pending-pressure-segments'
curl 'localhost:8080/api/v1/queries/restore-preconditions?project_id=1'

# 快照 / 审计 / 作业
curl 'localhost:8080/api/v1/snapshots?entity_type=project&entity_id=1'
curl 'localhost:8080/api/v1/audit?entity_type=project&entity_id=1'
curl 'localhost:8080/api/v1/jobs?status=pending'
```

## 8. 稳定分页

```bash
# 第一页
curl 'localhost:8080/api/v1/segments?limit=20'
# 后续页：使用上一页响应中的 next_cursor
curl 'localhost:8080/api/v1/segments?limit=20&cursor=20'
```
