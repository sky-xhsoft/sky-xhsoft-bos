# crm_opportunity 本地定义（商机看板入口增量脚本：用于已装示例包、且执行的是不含 CRM_OPPORTUNITY_BOARD 动作的旧版 configuration.hurl 的实例；新装实例无需执行，configuration.hurl 已包含。执行后须发布元数据）
GET {{base_url}}/api/meta/crm_opportunity
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
crm_opportunity: jsonpath "$.id"

# CRM_OPPORTUNITY_BOARD
POST {{base_url}}/api/data/sys_action
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM_OPPORTUNITY_BOARD",
  "description": "商机看板",
  "sys_table_id": {{crm_opportunity}},
  "displaytype": "listmenuitem",
  "priority": 10,
  "actiontype": "url",
  "scripts": "crm:board?table=crm_opportunity"
}
HTTP 201
