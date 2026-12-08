# Recipe：审查并变更 IAM

这个流程适用于角色、权限视图、对象授权和 user-role binding。IAM 结论只能来自服务端返回，
Skill 不自行合并角色、owner 或 grants 推断 allow/deny。

1. 固定 workspace ID，读取 `iam current-principal-roles`、`current-principal-capabilities` 和 `permission-schema`。
2. 对目标角色执行 `roles` 与 `role-permission-view --role-id`；对目标资源或对象授权读取对应详情。
3. 需要变更时，先保存当前 role/binding/grant 的真实 ID、版本和生命周期状态，确认是否存在 CAS 要求。
4. 使用目标命令的 `schema` 生成输入文件，并以 `--validate-file` 做本地结构校验；不得拼造版本或权限字段。
5. 明确写入对象、workspace、用户/角色、授权动作和回滚方式后再提交。跨 workspace 变更必须分别固定两侧 ID。
6. 提交后重新读取角色、binding 或 grant 详情，并用权限过滤列表或受控只读请求核验实际可见性。
7. 如果 Core/PDP 不可用、资源无法解析、版本冲突或返回未知状态，按 fail-closed 处理，保留原始 `code`/`reason`/`message`，不加本地 allow fallback。

删除或收回授权前必须先执行产品提供的 preflight/impact 查询；没有影响分析命令时，不把删除当作可安全自动化动作。

## 隔离角色的已验证边界

create-role 使用实时 permission-schema 的 schema_version、唯一 request_id、name、statements 和 data_privilege_mutations。
两类授权均为空会被拒绝；不要把400误报认证失败。测试指定表的读取权限时，可为无成员的隔离角色授予该表的 table.query，并在 data-privileges 中核对目标表。
按实时Schema把应用权限放入statements、SELECT放入data_privilege_mutations；不能把table.query塞进普通应用语句。

角色创建后回读 role-permission-view、role-members 和 data-privileges，确认没有额外授权或成员。
update-role-lifecycle 的JSON为 `{expected_lifecycle_version, target_state, reason_code, request_id}`；
expected_lifecycle_version必须来自最新服务返回。旧版本应冲突且原状态保持，不能重读后静默覆盖。
使用role-permission-view的整数expected_role_lifecycle_version或角色列表的lifecycle_version；
不要用view中用于诊断的字符串lifecycle_version。data-privileges需独立核对items中的目标表/action/privilege/source/drift_status，
不能用应用权限view代替数据权限回读。
测试生命周期active→disabled→active，不绑定真实成员。删除前 role-delete-impact 检查 binding/default/inheritance/pending 等，
仅在本次角色无引用且范围已授权时删除；最后角色列表应与基线一致。

table + select + grant 的数据权限变更要求非空 `row_column`；不改变现有行列规则时按正式合同显式提供
`"row_column":{"mode":"keep"}`，不能省略，也不能把keep解释为清除限制或任意选择新规则。
授权变更采用实时permission-schema及真实目标，下面仅示意这一条mutation的结构：

```json
{
  "operation":"grant", "action_id":"table.query", "resource_type":"table",
  "resource_id":"实际表ID", "privilege":"select", "with_grant_option":false,
  "row_column":{"mode":"keep"}
}
```

## 失败后的权限核验

遇到响应解码、策略冲突或写入失败时，保留原请求和错误，同时读取目标角色、
`data-privileges`、`role-inheritance-graph` 和影响分析。角色版本未变化仍需核对数据权限及
`drift_status`。缺少实际数据面证据时保留未知状态，暂停自动修复、重复变更和身份切换。

继承关系用 `role-inheritance-graph` 确认。直接授权与继承分别检查。
回收数据权限前按正式 schema 和当前 policy/lifecycle/data 版本准备请求，并独立验证目标权限是否移除。
