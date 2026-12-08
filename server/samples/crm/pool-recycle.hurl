# crm_account 本地定义（公海每日回收增量脚本：须在已装示例包版本 3、且团队已指向公海规则的实例上执行；按 no_deal_days 回收的规则 pool_no_deal 随 crm-workspace.json 安装，须在本脚本之后安装该包）
GET {{base_url}}/api/meta/crm_account
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
crm_account: jsonpath "$.id"

# CRM_POOL_RECYCLE
POST {{base_url}}/api/data/sys_action
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM_POOL_RECYCLE",
  "description": "公海回收",
  "sys_table_id": {{crm_account}},
  "displaytype": "objbutton",
  "priority": 10,
  "actiontype": "managed",
  "saveobj": "force",
  "filter": "{\"kind\":\"and\",\"terms\":[{\"kind\":\"predicate\",\"field\":\"assignee_id\",\"op\":\"notNull\"},{\"kind\":\"predicate\",\"field\":\"first_deal_on\",\"op\":\"isNull\"}]}",
  "scripts": "for (const row of api.query(\"crm_collaborator\", {account_id: api.record.id, isactive: \"Y\"}, {limit: 200})) api.update(row, {isactive: \"N\"});\napi.update(api.record, {assignee_id: \"\"}, {controlled: [\"assignee_id\"]});",
  "managed_options": "{\"parameters\":[],\"permission\":\"delegate\"}"
}
HTTP 201
[Captures]
pool_recycle: jsonpath "$.id"

# crm_account pool_recycle
PUT {{base_url}}/api/forms/{{crm_account}}/time-rules
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "anchor_fields": [
      "assigned_at",
      "last_follow_at"
    ],
    "anchor_pick": "latest",
    "offset_field": "team_id.pool_rule_id.idle_days",
    "unit": "days",
    "timezone": "Asia/Shanghai",
    "period": "daily",
    "condition": "assignee_id != null && first_deal_on == null && isactive == \"Y\"",
    "action_id": {{pool_recycle}}
  },
  "code": "pool_recycle"
}
HTTP 200
