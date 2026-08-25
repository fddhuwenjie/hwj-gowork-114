# 状态转换表

## 1. 施工项目（construction_project.status）

| 当前状态 | 目标状态 | 触发动作 | 前置条件 |
| --- | --- | --- | --- |
| draft 草稿 | filed 已备案 | 提交备案 | 必填字段完整、工期合法 |
| draft / filed | cancelled 已取消 | 取消 | — |
| filed 已备案 | approved 已审批 | 审批 | 影响区段已计算、保护方案规则版本已启用、风险等级已评定；冻结影响/方案/风险/监测规则 |
| approved 已审批 | cancelled 已取消 | 取消 | 无已确认/进行中的停气窗口 |
| approved 已审批 | briefed 已交底 | 交底确认 | 交底记录存在且幂等确认成功 |
| briefed 已交底 | excavating 开挖中 | 开挖确认 | 幂等确认；该项目的监测点全部处于 active 且生效区间覆盖工期 |
| excavating 开挖中 | repairing 修复中 | 开始修复 | 存在管线损伤类异常事件 |
| repairing 修复中 | testing 试压中 | 修复完成 | 全部损伤类异常已解决或关闭 |
| testing 试压中 | restore_review 复气复核 | 试压复核通过 | 待试压区段覆盖率为 100%（同事务流转） |
| restore_review 复气复核 | restored 已复气 | 许可签发 | 许可复核通过、前置条件全部满足（同事务流转） |
| restored 已复气 | closed 已关闭 | 关闭 | — |

## 2. 停气窗口（outage_window.status）

| 当前状态 | 目标状态 | 触发动作 | 前置条件 |
| --- | --- | --- | --- |
| planned 已计划 | confirmed 已确认 | 确认 | 无相邻施工窗口冲突；与项目保护方案启用同一事务 |
| planned / confirmed | cancelled 已取消 | 取消 | — |
| confirmed 已确认 | active 进行中 | 窗口扫描作业 | 到达 planned_start |
| active 进行中 | ended 已结束 | 窗口结束扫描/手工结束 | 到达 planned_end 或手工结束 |
| confirmed 已确认 | ended 已结束 | 窗口结束扫描 | 逾期未开始直接结束并记审计 |

## 3. 监测点（monitor_point.status）

| 当前状态 | 目标状态 | 触发动作 | 前置条件 |
| --- | --- | --- | --- |
| active 有效 | sealed 封存 | 封存 | 与异常事件生成同一事务 |
| active 有效 | disabled 停用 | 停用 | 项目已关闭或已取消 |
| sealed 封存 | active 有效 | 解封 | 关联异常已解决 |

## 4. 异常事件（incident.status）

| 当前状态 | 目标状态 | 触发动作 | 前置条件 |
| --- | --- | --- | --- |
| open 待处理 | processing 处理中 | 开始处置 | — |
| open / processing | resolved 已解决 | 解决 | 处置说明必填 |
| resolved 已解决 | closed 已关闭 | 关闭 | — |

异常等级升级路径：minor → major → critical（人工升级或超时升级作业）。

## 5. 试压记录（pressure_test）

| 当前状态 | 目标状态 | 触发动作 | 前置条件 |
| --- | --- | --- | --- |
| pending 待复核 | passed 复核通过 | 复核 | 复核结论为通过；若待试压区段覆盖达成则同事务推进项目状态 |
| pending 待复核 | failed 复核不通过 | 复核 | 复核结论为不通过 |

## 6. 恢复供气许可（restore_permit.status）

| 当前状态 | 目标状态 | 触发动作 | 前置条件 |
| --- | --- | --- | --- |
| reviewing 复核中 | approved 复核通过 | 复核 | 复核人 ≠ 申请人；复气前置条件全部满足 |
| reviewing 复核中 | rejected 已驳回 | 复核 | 复核人 ≠ 申请人 |
| approved 复核通过 | issued 已签发 | 签发 | 项目处于 restore_review；同事务将项目置为 restored 并写快照 |

## 7. 管段 / 阀门 / 调压站

- 管段：in_service ↔ suspended → retired（retired 终态）。
- 阀门：open ↔ closed ↔ maintenance。
- 调压站：running ↔ standby ↔ maintenance。

## 8. 后台作业（job.status）

| 当前状态 | 目标状态 | 说明 |
| --- | --- | --- |
| pending 待执行 | running 执行中 | 调度器抢占（乐观认领） |
| running 执行中 | done 已完成 | 处理器执行成功 |
| running 执行中 | failed 待重试 | 执行失败且 attempts < max_attempts，按退避时间重排 |
| running 执行中 | dead 已放弃 | attempts 达到上限 |
| running 执行中 | pending 待执行 | 进程重启恢复：启动时将遗留 running 重置为 pending |
