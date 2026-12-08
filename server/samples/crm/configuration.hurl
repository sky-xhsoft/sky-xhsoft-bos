# crm_account 本地定义
GET {{base_url}}/api/meta/crm_account
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
crm_account: jsonpath "$.id"
crm_account__account_no: jsonpath "$.fields[?(@.key == 'account_no')].id" nth 0
crm_account__active_collaborators: jsonpath "$.fields[?(@.key == 'active_collaborators')].id" nth 0
crm_account__first_deal_on: jsonpath "$.fields[?(@.key == 'first_deal_on')].id" nth 0
crm_account__last_follow_at: jsonpath "$.fields[?(@.key == 'last_follow_at')].id" nth 0
crm_account__signed_amount: jsonpath "$.fields[?(@.key == 'signed_amount')].id" nth 0

# crm_contact 本地定义
GET {{base_url}}/api/meta/crm_contact
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
crm_contact__last_follow_at: jsonpath "$.fields[?(@.key == 'last_follow_at')].id" nth 0

# crm_team 本地定义
GET {{base_url}}/api/meta/crm_team
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
crm_team__claim_limit: jsonpath "$.fields[?(@.key == 'claim_limit')].id" nth 0

# crm_campaign 本地定义
GET {{base_url}}/api/meta/crm_campaign
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
crm_campaign: jsonpath "$.id"
crm_campaign__actual_cost: jsonpath "$.fields[?(@.key == 'actual_cost')].id" nth 0
crm_campaign__budget: jsonpath "$.fields[?(@.key == 'budget')].id" nth 0
crm_campaign__conversion_rate: jsonpath "$.fields[?(@.key == 'conversion_rate')].id" nth 0
crm_campaign__converted_count: jsonpath "$.fields[?(@.key == 'converted_count')].id" nth 0
crm_campaign__deal_amount: jsonpath "$.fields[?(@.key == 'deal_amount')].id" nth 0
crm_campaign__lead_count: jsonpath "$.fields[?(@.key == 'lead_count')].id" nth 0
crm_campaign__roi_pct: jsonpath "$.fields[?(@.key == 'roi_pct')].id" nth 0

# crm_lead 本地定义
GET {{base_url}}/api/meta/crm_lead
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
crm_lead: jsonpath "$.id"
crm_lead__last_follow_at: jsonpath "$.fields[?(@.key == 'last_follow_at')].id" nth 0

# crm_opportunity 本地定义
GET {{base_url}}/api/meta/crm_opportunity
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
crm_opportunity: jsonpath "$.id"
crm_opportunity__expected_amount: jsonpath "$.fields[?(@.key == 'expected_amount')].id" nth 0
crm_opportunity__last_follow_at: jsonpath "$.fields[?(@.key == 'last_follow_at')].id" nth 0
crm_opportunity__name: jsonpath "$.fields[?(@.key == 'name')].id" nth 0
crm_opportunity__probability: jsonpath "$.fields[?(@.key == 'probability')].id" nth 0
crm_opportunity__quote_amount: jsonpath "$.fields[?(@.key == 'quote_amount')].id" nth 0
crm_opportunity__quote_count: jsonpath "$.fields[?(@.key == 'quote_count')].id" nth 0
crm_opportunity__stage_code: jsonpath "$.fields[?(@.key == 'stage_code')].id" nth 0
crm_opportunity__stage_probability: jsonpath "$.fields[?(@.key == 'stage_probability')].id" nth 0

# crm_task 本地定义
GET {{base_url}}/api/meta/crm_task
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
crm_task: jsonpath "$.id"
crm_task__due_at: jsonpath "$.fields[?(@.key == 'due_at')].id" nth 0

# crm_product 本地定义
GET {{base_url}}/api/meta/crm_product
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
crm_product: jsonpath "$.id"
crm_product__cost_price: jsonpath "$.fields[?(@.key == 'cost_price')].id" nth 0

# crm_quote 本地定义
GET {{base_url}}/api/meta/crm_quote
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
crm_quote: jsonpath "$.id"
crm_quote__active_lines: jsonpath "$.fields[?(@.key == 'active_lines')].id" nth 0
crm_quote__discount_amount: jsonpath "$.fields[?(@.key == 'discount_amount')].id" nth 0
crm_quote__max_discount_pct: jsonpath "$.fields[?(@.key == 'max_discount_pct')].id" nth 0
crm_quote__review_required: jsonpath "$.fields[?(@.key == 'review_required')].id" nth 0
crm_quote__subtotal: jsonpath "$.fields[?(@.key == 'subtotal')].id" nth 0
crm_quote__tax_amount: jsonpath "$.fields[?(@.key == 'tax_amount')].id" nth 0
crm_quote__total_amount: jsonpath "$.fields[?(@.key == 'total_amount')].id" nth 0

# crm_quote_line 本地定义
GET {{base_url}}/api/meta/crm_quote_line
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
crm_quote_line__product_id: jsonpath "$.fields[?(@.key == 'product_id')].id" nth 0
crm_quote_line__line_amount: jsonpath "$.fields[?(@.key == 'line_amount')].id" nth 0
crm_quote_line__unit_price: jsonpath "$.fields[?(@.key == 'unit_price')].id" nth 0

# crm_contract 本地定义
GET {{base_url}}/api/meta/crm_contract
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
crm_contract: jsonpath "$.id"
crm_contract__amount: jsonpath "$.fields[?(@.key == 'amount')].id" nth 0
crm_contract__contract_no: jsonpath "$.fields[?(@.key == 'contract_no')].id" nth 0
crm_contract__contract_state: jsonpath "$.fields[?(@.key == 'contract_state')].id" nth 0
crm_contract__paid_amount: jsonpath "$.fields[?(@.key == 'paid_amount')].id" nth 0
crm_contract__quote_deadline: jsonpath "$.fields[?(@.key == 'quote_deadline')].id" nth 0
crm_contract__unpaid_amount: jsonpath "$.fields[?(@.key == 'unpaid_amount')].id" nth 0

# crm_payment_plan 本地定义
GET {{base_url}}/api/meta/crm_payment_plan
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
crm_payment_plan: jsonpath "$.id"
crm_payment_plan__due_on: jsonpath "$.fields[?(@.key == 'due_on')].id" nth 0
crm_payment_plan__received_amount: jsonpath "$.fields[?(@.key == 'received_amount')].id" nth 0

# crm_payment 本地定义
GET {{base_url}}/api/meta/crm_payment
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
crm_payment: jsonpath "$.id"
crm_payment__amount: jsonpath "$.fields[?(@.key == 'amount')].id" nth 0
crm_payment__payment_no: jsonpath "$.fields[?(@.key == 'payment_no')].id" nth 0

# crm_invoice 本地定义
GET {{base_url}}/api/meta/crm_invoice
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
crm_invoice: jsonpath "$.id"

# crm_service_case 本地定义
GET {{base_url}}/api/meta/crm_service_case
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
crm_service_case: jsonpath "$.id"

# CRM 销售
POST {{base_url}}/api/data/sys_groups
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM 销售",
  "description": "客户关系销售示例角色"
}
HTTP 201
[Captures]
sales_role: jsonpath "$.id"

# CRM 主管
POST {{base_url}}/api/data/sys_groups
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM 主管",
  "description": "客户关系团队主管示例角色"
}
HTTP 201
[Captures]
manager_role: jsonpath "$.id"

# 阶段 WON
GET {{base_url}}/api/data/crm_stage?filter=%7B%22code%22%3A%22WON%22%7D&page_size=2
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
stage_WON: jsonpath "$.rows[0].id"

# 阶段 LOST
GET {{base_url}}/api/data/crm_stage?filter=%7B%22code%22%3A%22LOST%22%7D&page_size=2
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
stage_LOST: jsonpath "$.rows[0].id"

# crm_account last_follow_at
PUT {{base_url}}/api/fields/{{crm_account__last_follow_at}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "aggregate",
    "timing": "save",
    "source_form": "crm_activity",
    "relation": "account_id",
    "aggregate": "MAX",
    "filter": "detail.isactive == \"Y\"",
    "source_field": "occurred_at"
  }
}
HTTP 200

# crm_contact last_follow_at
PUT {{base_url}}/api/fields/{{crm_contact__last_follow_at}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "aggregate",
    "timing": "save",
    "source_form": "crm_activity",
    "relation": "contact_id",
    "aggregate": "MAX",
    "filter": "detail.isactive == \"Y\"",
    "source_field": "occurred_at"
  }
}
HTTP 200

# crm_opportunity last_follow_at
PUT {{base_url}}/api/fields/{{crm_opportunity__last_follow_at}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "aggregate",
    "timing": "save",
    "source_form": "crm_activity",
    "relation": "opportunity_id",
    "aggregate": "MAX",
    "filter": "detail.isactive == \"Y\"",
    "source_field": "occurred_at"
  }
}
HTTP 200

# crm_lead last_follow_at
PUT {{base_url}}/api/fields/{{crm_lead__last_follow_at}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "aggregate",
    "timing": "save",
    "source_form": "crm_activity",
    "relation": "lead_id",
    "aggregate": "MAX",
    "filter": "detail.isactive == \"Y\"",
    "source_field": "occurred_at"
  }
}
HTTP 200

# crm_account first_deal_on
PUT {{base_url}}/api/fields/{{crm_account__first_deal_on}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "aggregate",
    "timing": "save",
    "source_form": "crm_contract",
    "relation": "account_id",
    "aggregate": "MIN",
    "filter": "detail.isactive == \"Y\" && detail.contract_state != \"TERMINATED\"",
    "source_field": "signed_on"
  }
}
HTTP 200

# crm_account signed_amount
PUT {{base_url}}/api/fields/{{crm_account__signed_amount}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "aggregate",
    "timing": "save",
    "source_form": "crm_contract",
    "relation": "account_id",
    "aggregate": "SUM",
    "filter": "detail.isactive == \"Y\" && detail.contract_state != \"TERMINATED\"",
    "source_field": "amount"
  }
}
HTTP 200

# crm_campaign lead_count
PUT {{base_url}}/api/fields/{{crm_campaign__lead_count}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "aggregate",
    "timing": "save",
    "source_form": "crm_lead",
    "relation": "campaign_id",
    "aggregate": "COUNT",
    "filter": "detail.isactive == \"Y\""
  }
}
HTTP 200

# crm_campaign converted_count
PUT {{base_url}}/api/fields/{{crm_campaign__converted_count}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "aggregate",
    "timing": "save",
    "source_form": "crm_lead",
    "relation": "campaign_id",
    "aggregate": "COUNT",
    "filter": "detail.isactive == \"Y\" && detail.lead_state == \"CONVERTED\""
  }
}
HTTP 200

# crm_campaign deal_amount
PUT {{base_url}}/api/fields/{{crm_campaign__deal_amount}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "aggregate",
    "timing": "save",
    "source_form": "crm_account",
    "relation": "campaign_id",
    "aggregate": "SUM",
    "filter": "detail.isactive == \"Y\"",
    "source_field": "signed_amount"
  }
}
HTTP 200

# crm_campaign conversion_rate
PUT {{base_url}}/api/fields/{{crm_campaign__conversion_rate}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "formula",
    "timing": "save",
    "expression": "round(100 * converted_count / lead_count, 2)"
  }
}
HTTP 200

# crm_campaign roi_pct
PUT {{base_url}}/api/fields/{{crm_campaign__roi_pct}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "formula",
    "timing": "save",
    "expression": "round(100 * (deal_amount - actual_cost) / actual_cost, 2)"
  }
}
HTTP 200

# crm_opportunity stage_probability
PUT {{base_url}}/api/fields/{{crm_opportunity__stage_probability}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "snapshot",
    "timing": "reference_change",
    "source_form": "crm_stage",
    "relation": "stage_id",
    "source_field": "probability",
    "allow_override": false
  }
}
HTTP 200

# crm_opportunity stage_code
PUT {{base_url}}/api/fields/{{crm_opportunity__stage_code}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "snapshot",
    "timing": "reference_change",
    "source_form": "crm_stage",
    "relation": "stage_id",
    "source_field": "code",
    "allow_override": false
  }
}
HTTP 200

# crm_opportunity quote_count
PUT {{base_url}}/api/fields/{{crm_opportunity__quote_count}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "aggregate",
    "timing": "save",
    "source_form": "crm_quote",
    "relation": "opportunity_id",
    "aggregate": "COUNT",
    "filter": "detail.isactive == \"Y\" && detail.superseded_flag == \"N\""
  }
}
HTTP 200

# crm_contract deal_target
PUT {{base_url}}/api/forms/{{crm_contract}}/parameters
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "type": "N",
    "value": "1000000",
    "business_readable": true
  },
  "code": "deal_target"
}
HTTP 200

# crm_opportunity initial_probability
PUT {{base_url}}/api/forms/{{crm_opportunity}}/parameters
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "type": "N",
    "value": "10"
  },
  "code": "initial_probability"
}
HTTP 200

# crm_opportunity probability
PUT {{base_url}}/api/fields/{{crm_opportunity__probability}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "formula",
    "timing": "save",
    "expression": "coalesce(stage_probability, param.initial_probability)"
  }
}
HTTP 200

# crm_opportunity quote_amount
PUT {{base_url}}/api/fields/{{crm_opportunity__quote_amount}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "aggregate",
    "timing": "save",
    "source_form": "crm_quote",
    "relation": "opportunity_id",
    "aggregate": "SUM",
    "filter": "detail.isactive == \"Y\" && detail.superseded_flag == \"N\" && (detail.quote_state == \"APPROVED\" || detail.quote_state == \"SENT\" || detail.quote_state == \"ACCEPTED\")",
    "source_field": "total_amount"
  }
}
HTTP 200

# crm_opportunity expected_amount
PUT {{base_url}}/api/fields/{{crm_opportunity__expected_amount}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "formula",
    "timing": "save",
    "expression": "coalesce(manual_amount, quote_amount)"
  }
}
HTTP 200

# crm_quote_line unit_price
PUT {{base_url}}/api/fields/{{crm_quote_line__unit_price}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "snapshot",
    "timing": "reference_change",
    "source_form": "crm_product",
    "relation": "product_id",
    "source_field": "standard_price",
    "allow_override": true
  }
}
HTTP 200

# crm_quote_line line_amount
PUT {{base_url}}/api/fields/{{crm_quote_line__line_amount}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "formula",
    "timing": "save",
    "expression": "round(quantity * unit_price * (1 - discount_pct / 100), 2)"
  }
}
HTTP 200

# crm_quote subtotal
PUT {{base_url}}/api/fields/{{crm_quote__subtotal}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "aggregate",
    "timing": "save",
    "source_form": "crm_quote_line",
    "relation": "quote_id",
    "aggregate": "SUM",
    "filter": "detail.isactive == \"Y\"",
    "source_field": "line_amount"
  }
}
HTTP 200

# crm_quote max_discount_pct
PUT {{base_url}}/api/fields/{{crm_quote__max_discount_pct}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "aggregate",
    "timing": "save",
    "source_form": "crm_quote_line",
    "relation": "quote_id",
    "aggregate": "MAX",
    "filter": "detail.isactive == \"Y\"",
    "expression": "100 * (1 - (1 - detail.discount_pct / 100) * (1 - discount_pct / 100))"
  }
}
HTTP 200

# crm_quote discount_amount
PUT {{base_url}}/api/fields/{{crm_quote__discount_amount}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "formula",
    "timing": "save",
    "expression": "round(subtotal * discount_pct / 100, 2)"
  }
}
HTTP 200

# crm_quote tax_amount
PUT {{base_url}}/api/fields/{{crm_quote__tax_amount}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "formula",
    "timing": "save",
    "expression": "round((subtotal - discount_amount) * tax_pct / 100, 2)"
  }
}
HTTP 200

# crm_quote total_amount
PUT {{base_url}}/api/fields/{{crm_quote__total_amount}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "formula",
    "timing": "save",
    "expression": "subtotal - discount_amount + tax_amount"
  }
}
HTTP 200

# crm_quote amount_limit
PUT {{base_url}}/api/forms/{{crm_quote}}/parameters
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "type": "N",
    "value": "100000"
  },
  "code": "amount_limit"
}
HTTP 200

# crm_quote discount_limit
PUT {{base_url}}/api/forms/{{crm_quote}}/parameters
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "type": "N",
    "value": "20"
  },
  "code": "discount_limit"
}
HTTP 200

# crm_quote review_required
PUT {{base_url}}/api/fields/{{crm_quote__review_required}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "formula",
    "timing": "save",
    "expression": "choose(total_amount > param.amount_limit || max_discount_pct > param.discount_limit, \"Y\", \"N\")"
  }
}
HTTP 200

# crm_contract paid_amount
PUT {{base_url}}/api/fields/{{crm_contract__paid_amount}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "aggregate",
    "timing": "save",
    "source_form": "crm_payment",
    "relation": "contract_id",
    "aggregate": "SUM",
    "filter": "detail.isactive == \"Y\"",
    "source_field": "amount"
  }
}
HTTP 200

# crm_contract unpaid_amount
PUT {{base_url}}/api/fields/{{crm_contract__unpaid_amount}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "formula",
    "timing": "save",
    "expression": "amount - paid_amount"
  }
}
HTTP 200

# crm_payment_plan received_amount
PUT {{base_url}}/api/fields/{{crm_payment_plan__received_amount}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "aggregate",
    "timing": "save",
    "source_form": "crm_payment",
    "relation": "plan_id",
    "aggregate": "SUM",
    "filter": "detail.isactive == \"Y\"",
    "source_field": "amount"
  }
}
HTTP 200

# crm_account duplicate-rules/match
PUT {{base_url}}/api/forms/{{crm_account}}/duplicate-rules/match
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "groups": [
      {
        "mode": "any",
        "effect": "warn",
        "fields": {
          "name": "fold",
          "phone": "phone",
          "email": "email"
        }
      }
    ]
  },
  "version": ""
}
HTTP 200

# crm_lead duplicate-rules/match
PUT {{base_url}}/api/forms/{{crm_lead}}/duplicate-rules/match
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "groups": [
      {
        "mode": "any",
        "effect": "warn",
        "fields": {
          "company_name": "fold",
          "mobile": "phone",
          "email": "email"
        }
      }
    ]
  },
  "version": ""
}
HTTP 200

# CRM_CLOSE_OPPORTUNITY
POST {{base_url}}/api/data/sys_action
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM_CLOSE_OPPORTUNITY",
  "description": "记录关闭日期",
  "sys_table_id": {{crm_opportunity}},
  "displaytype": "tabbutton",
  "priority": 10,
  "actiontype": "managed",
  "saveobj": "force",
  "filter": "{\"kind\":\"predicate\",\"field\":\"stage_id\",\"op\":\"in\",\"values\":[\"{{stage_WON}}\",\"{{stage_LOST}}\"]}",
  "scripts": "if (api.text(api.field(\"closed_on\")) === \"\") {\n  api.update(api.record, {closed_on: api.field(\"modifieddate\")}, {controlled: [\"closed_on\"]});\n}",
  "managed_options": "{\"parameters\":[]}"
}
HTTP 201
[Captures]
close_opportunity: jsonpath "$.id"

# CRM_NEW_QUOTE
POST {{base_url}}/api/data/sys_action
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM_NEW_QUOTE",
  "description": "新建报价",
  "sys_table_id": {{crm_opportunity}},
  "displaytype": "objmenuitem",
  "priority": 20,
  "actiontype": "url",
  "scripts": "new:crm_quote"
}
HTTP 201

# CRM_ACCEPTED_QUOTES
POST {{base_url}}/api/data/sys_action
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM_ACCEPTED_QUOTES",
  "description": "生成合同",
  "sys_table_id": {{crm_opportunity}},
  "displaytype": "objmenuitem",
  "priority": 21,
  "actiontype": "url",
  "scripts": "list:crm_quote?opportunity_id=$OBJECTID$&quote_state=ACCEPTED&superseded_flag=N",
  "filter": "{\"kind\":\"predicate\",\"field\":\"stage_id\",\"op\":\"eq\",\"values\":[\"{{stage_WON}}\"]}"
}
HTTP 201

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

# CRM_RESOLVE_CASE
POST {{base_url}}/api/data/sys_action
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM_RESOLVE_CASE",
  "description": "记录解决时间",
  "sys_table_id": {{crm_service_case}},
  "displaytype": "tabbutton",
  "priority": 10,
  "actiontype": "managed",
  "saveobj": "force",
  "filter": "{\"kind\":\"predicate\",\"field\":\"case_state\",\"op\":\"eq\",\"values\":[\"RESOLVED\"]}",
  "scripts": "if (api.text(api.field(\"resolved_at\")) === \"\") {\n  api.update(api.record, {resolved_at: api.field(\"modifieddate\")}, {controlled: [\"resolved_at\"]});\n}",
  "managed_options": "{\"parameters\":[]}"
}
HTTP 201
[Captures]
resolve_case: jsonpath "$.id"

# CRM_RECORD_FOLLOW
POST {{base_url}}/api/data/sys_action
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM_RECORD_FOLLOW",
  "description": "完成计划并记跟进",
  "sys_table_id": {{crm_task}},
  "displaytype": "tabbutton",
  "priority": 10,
  "actiontype": "managed",
  "saveobj": "force",
  "filter": "{\"kind\":\"predicate\",\"field\":\"task_state\",\"op\":\"eq\",\"values\":[\"DONE\"]}",
  "scripts": "if (api.text(api.field(\"done_at\")) === \"\") {\n  api.update(api.record, {done_at: api.field(\"modifieddate\")}, {controlled: [\"done_at\"]});\n}\nif (api.text(api.field(\"kind\")) === \"CALL\") {\n  api.create(\"crm_activity\", {task_id: api.field(\"id\"), subject: api.field(\"subject\"), assignee_id: api.field(\"assignee_id\"), body: api.field(\"result_note\"), occurred_at: api.field(\"done_at\"), channel: \"CALL\", account_id: api.field(\"account_id\"), contact_id: api.field(\"contact_id\"), opportunity_id: api.field(\"opportunity_id\"), lead_id: api.field(\"lead_id\")}, {controlled: [\"task_id\"]});\n}\nif (api.text(api.field(\"kind\")) === \"MEETING\") {\n  api.create(\"crm_activity\", {task_id: api.field(\"id\"), subject: api.field(\"subject\"), assignee_id: api.field(\"assignee_id\"), body: api.field(\"result_note\"), occurred_at: api.field(\"done_at\"), channel: \"MEETING\", account_id: api.field(\"account_id\"), contact_id: api.field(\"contact_id\"), opportunity_id: api.field(\"opportunity_id\"), lead_id: api.field(\"lead_id\")}, {controlled: [\"task_id\"]});\n}\nif (api.text(api.field(\"kind\")) === \"TASK\") {\n  api.create(\"crm_activity\", {task_id: api.field(\"id\"), subject: api.field(\"subject\"), assignee_id: api.field(\"assignee_id\"), body: api.field(\"result_note\"), occurred_at: api.field(\"done_at\"), channel: api.field(\"result_channel\"), account_id: api.field(\"account_id\"), contact_id: api.field(\"contact_id\"), opportunity_id: api.field(\"opportunity_id\"), lead_id: api.field(\"lead_id\")}, {controlled: [\"task_id\"]});\n}",
  "managed_options": "{\"parameters\":[]}"
}
HTTP 201
[Captures]
record_follow: jsonpath "$.id"

# CRM_MARK_REPLACED
POST {{base_url}}/api/data/sys_action
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM_MARK_REPLACED",
  "description": "标记为替代件",
  "sys_table_id": {{crm_quote}},
  "displaytype": "objbutton",
  "priority": 10,
  "actiontype": "managed",
  "saveobj": "force",
  "scripts": "api.update(api.record, {superseded_flag: \"Y\"}, {controlled: [\"superseded_flag\"]});",
  "managed_options": "{\"parameters\":[],\"permission\":\"delegate\"}"
}
HTTP 201
[Captures]
mark_replaced: jsonpath "$.id"

# CRM_MAKE_CONTRACT
POST {{base_url}}/api/data/sys_action
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM_MAKE_CONTRACT",
  "description": "生成合同",
  "sys_table_id": {{crm_quote}},
  "displaytype": "objbutton",
  "priority": 10,
  "actiontype": "managed",
  "saveobj": "force",
  "filter": "{\"kind\":\"and\",\"terms\":[{\"kind\":\"predicate\",\"field\":\"quote_state\",\"op\":\"eq\",\"values\":[\"ACCEPTED\"]},{\"kind\":\"predicate\",\"field\":\"superseded_flag\",\"op\":\"eq\",\"values\":[\"N\"]}]}",
  "scripts": "let account;\nlet contract;\nlet existing;\naccount = api.select(\"crm_account\", api.field(\"account_id\"));\nif (api.text(api.field(\"generated_contract_id\")) === \"\") {\n  contract = api.create(\"crm_contract\", {quote_id: api.field(\"id\"), account_id: api.field(\"account_id\"), amount: api.field(\"total_amount\"), team_id: api.get(account, \"team_id\"), assignee_id: api.field(\"assignee_id\"), name: api.param(\"name\"), signed_on: api.param(\"signed\"), start_on: api.param(\"start\"), end_on: api.param(\"end\")}, {controlled: [\"quote_id\"]});\n}\nif (api.text(api.field(\"generated_contract_id\")) === \"\") {\n  api.update(api.record, {generated_contract_id: contract.id}, {controlled: [\"generated_contract_id\"]});\n}\nexisting = api.select(\"crm_contract\", api.field(\"generated_contract_id\"));\nif (api.ids.length === 1) return {open: existing};",
  "managed_options": "{\"parameters\":[{\"key\":\"name\",\"label\":\"合同名称\",\"required\":true},{\"key\":\"signed\",\"label\":\"签订日期\",\"required\":true},{\"key\":\"start\",\"label\":\"开始日期\",\"required\":true},{\"key\":\"end\",\"label\":\"结束日期\",\"required\":true}]}"
}
HTTP 201
[Captures]
make_contract: jsonpath "$.id"

# CRM_MERGE_ACCOUNT
POST {{base_url}}/api/data/sys_action
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM_MERGE_ACCOUNT",
  "description": "确认合并",
  "sys_table_id": {{crm_account}},
  "displaytype": "listmenuitem",
  "priority": 10,
  "actiontype": "managed",
  "saveobj": "force",
  "comments": "请确认执行此操作",
  "scripts": "api.select(\"crm_account\", api.record.id);",
  "managed_options": "{\"parameters\":[],\"permission\":\"delegate\"}"
}
HTTP 201
[Captures]
merge_account: jsonpath "$.id"

# CRM_ARCHIVE_ACCOUNT
POST {{base_url}}/api/data/sys_action
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM_ARCHIVE_ACCOUNT",
  "description": "归档来源",
  "sys_table_id": {{crm_account}},
  "displaytype": "tabbutton",
  "priority": 10,
  "actiontype": "managed",
  "saveobj": "force",
  "comments": "请确认执行此操作",
  "scripts": "api.update(api.record, {isactive: \"N\"});",
  "managed_options": "{\"parameters\":[],\"permission\":\"delegate\"}"
}
HTTP 201
[Captures]
archive_account: jsonpath "$.id"

# crm_account duplicate-rules/merge
PUT {{base_url}}/api/forms/{{crm_account}}/duplicate-rules/merge
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "keep": "selected",
    "fields": {
      "phone": "choose",
      "email": "choose",
      "address": "choose",
      "notes": "choose"
    },
    "relations": [
      {
        "table": "crm_account",
        "field": "parent_id",
        "policy": "move"
      },
      {
        "table": "crm_contact",
        "field": "account_id",
        "policy": "move"
      },
      {
        "table": "crm_collaborator",
        "field": "account_id",
        "policy": "move"
      },
      {
        "table": "crm_lead",
        "field": "account_id",
        "policy": "history"
      },
      {
        "table": "crm_opportunity",
        "field": "account_id",
        "policy": "move"
      },
      {
        "table": "crm_task",
        "field": "account_id",
        "policy": "move"
      },
      {
        "table": "crm_activity",
        "field": "account_id",
        "policy": "move"
      },
      {
        "table": "crm_quote",
        "field": "account_id",
        "policy": "move"
      },
      {
        "table": "crm_contract",
        "field": "account_id",
        "policy": "move"
      },
      {
        "table": "crm_service_case",
        "field": "account_id",
        "policy": "move"
      }
    ],
    "merge_action": {{merge_account}},
    "archive_action": {{archive_account}}
  },
  "version": ""
}
HTTP 200

# CRM_MERGE_LEAD
POST {{base_url}}/api/data/sys_action
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM_MERGE_LEAD",
  "description": "确认合并",
  "sys_table_id": {{crm_lead}},
  "displaytype": "listmenuitem",
  "priority": 10,
  "actiontype": "managed",
  "saveobj": "force",
  "comments": "请确认执行此操作",
  "scripts": "api.select(\"crm_lead\", api.record.id);",
  "managed_options": "{\"parameters\":[],\"permission\":\"delegate\"}"
}
HTTP 201
[Captures]
merge_lead: jsonpath "$.id"

# CRM_ARCHIVE_LEAD
POST {{base_url}}/api/data/sys_action
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM_ARCHIVE_LEAD",
  "description": "归档来源",
  "sys_table_id": {{crm_lead}},
  "displaytype": "tabbutton",
  "priority": 10,
  "actiontype": "managed",
  "saveobj": "force",
  "comments": "请确认执行此操作",
  "scripts": "api.update(api.record, {isactive: \"N\"});",
  "managed_options": "{\"parameters\":[],\"permission\":\"delegate\"}"
}
HTTP 201
[Captures]
archive_lead: jsonpath "$.id"

# crm_lead duplicate-rules/merge
PUT {{base_url}}/api/forms/{{crm_lead}}/duplicate-rules/merge
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "keep": "selected",
    "fields": {
      "contact_name": "choose",
      "mobile": "choose",
      "email": "choose"
    },
    "relations": [
      {
        "table": "crm_task",
        "field": "lead_id",
        "policy": "move"
      },
      {
        "table": "crm_activity",
        "field": "lead_id",
        "policy": "move"
      }
    ],
    "merge_action": {{merge_lead}},
    "archive_action": {{archive_lead}}
  },
  "version": ""
}
HTTP 200

# crm_task state/model
PUT {{base_url}}/api/forms/{{crm_task}}/state/model
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "field": "task_state",
    "states": [
      {
        "value": "TODO",
        "sort": 10,
        "terminal": false
      },
      {
        "value": "DOING",
        "sort": 20,
        "terminal": false
      },
      {
        "value": "DONE",
        "sort": 30,
        "terminal": true
      },
      {
        "value": "CANCELLED",
        "sort": 40,
        "terminal": true
      }
    ]
  }
}
HTTP 200

# crm_task begin
PUT {{base_url}}/api/forms/{{crm_task}}/state/transitions
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "source": "TODO",
    "target": "DOING"
  },
  "code": "begin"
}
HTTP 200

# crm_task finish
PUT {{base_url}}/api/forms/{{crm_task}}/state/transitions
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "source": "DOING",
    "target": "DONE",
    "condition": "result_note != null && result_note != \"\"",
    "action_id": {{record_follow}}
  },
  "code": "finish"
}
HTTP 200

# crm_task cancel_todo
PUT {{base_url}}/api/forms/{{crm_task}}/state/transitions
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "source": "TODO",
    "target": "CANCELLED",
    "confirmation": "确认取消计划？"
  },
  "code": "cancel_todo"
}
HTTP 200

# crm_task cancel_doing
PUT {{base_url}}/api/forms/{{crm_task}}/state/transitions
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "source": "DOING",
    "target": "CANCELLED",
    "confirmation": "确认取消计划？"
  },
  "code": "cancel_doing"
}
HTTP 200

# crm_service_case state/model
PUT {{base_url}}/api/forms/{{crm_service_case}}/state/model
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "field": "case_state",
    "states": [
      {
        "value": "OPEN",
        "sort": 10,
        "terminal": false
      },
      {
        "value": "WORKING",
        "sort": 20,
        "terminal": false
      },
      {
        "value": "RESOLVED",
        "sort": 30,
        "terminal": false
      },
      {
        "value": "CLOSED",
        "sort": 40,
        "terminal": true
      }
    ]
  }
}
HTTP 200

# crm_service_case accept
PUT {{base_url}}/api/forms/{{crm_service_case}}/state/transitions
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "source": "OPEN",
    "target": "WORKING"
  },
  "code": "accept"
}
HTTP 200

# crm_service_case resolve
PUT {{base_url}}/api/forms/{{crm_service_case}}/state/transitions
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "source": "WORKING",
    "target": "RESOLVED",
    "condition": "solution != null && solution != \"\"",
    "action_id": {{resolve_case}}
  },
  "code": "resolve"
}
HTTP 200

# crm_service_case close
PUT {{base_url}}/api/forms/{{crm_service_case}}/state/transitions
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "source": "RESOLVED",
    "target": "CLOSED"
  },
  "code": "close"
}
HTTP 200

# crm_invoice state/model
PUT {{base_url}}/api/forms/{{crm_invoice}}/state/model
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "field": "invoice_state",
    "states": [
      {
        "value": "REQUESTED",
        "sort": 10,
        "terminal": false
      },
      {
        "value": "ISSUED",
        "sort": 20,
        "terminal": false
      },
      {
        "value": "VOID",
        "sort": 30,
        "terminal": true
      }
    ]
  }
}
HTTP 200

# crm_invoice issue
PUT {{base_url}}/api/forms/{{crm_invoice}}/state/transitions
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "source": "REQUESTED",
    "target": "ISSUED",
    "condition": "invoice_no != null && issued_on != null",
    "role_id": {{manager_role}}
  },
  "code": "issue"
}
HTTP 200

# crm_invoice void_requested
PUT {{base_url}}/api/forms/{{crm_invoice}}/state/transitions
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "source": "REQUESTED",
    "target": "VOID",
    "confirmation": "确认作废？",
    "role_id": {{manager_role}}
  },
  "code": "void_requested"
}
HTTP 200

# crm_invoice void_issued
PUT {{base_url}}/api/forms/{{crm_invoice}}/state/transitions
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "source": "ISSUED",
    "target": "VOID",
    "confirmation": "确认作废？",
    "role_id": {{manager_role}}
  },
  "code": "void_issued"
}
HTTP 200

# crm_quote state/model
PUT {{base_url}}/api/forms/{{crm_quote}}/state/model
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "field": "quote_state",
    "states": [
      {
        "value": "DRAFT",
        "sort": 10,
        "terminal": false
      },
      {
        "value": "REVIEW",
        "sort": 20,
        "terminal": false
      },
      {
        "value": "APPROVED",
        "sort": 30,
        "terminal": false
      },
      {
        "value": "SENT",
        "sort": 40,
        "terminal": false
      },
      {
        "value": "ACCEPTED",
        "sort": 50,
        "terminal": true
      },
      {
        "value": "REJECTED",
        "sort": 60,
        "terminal": true
      }
    ]
  }
}
HTTP 200

# crm_quote state/workflow
PUT {{base_url}}/api/forms/{{crm_quote}}/state/workflow
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "roles": {
      "status": "review_status",
      "au_state": "review_state",
      "au_pi_id": "review_phase_id",
      "round_no": "round_no",
      "execution_id": "execution_id",
      "version": "version",
      "isactive": "isactive"
    }
  }
}
HTTP 200

# crm_quote pending
PUT {{base_url}}/api/forms/{{crm_quote}}/state/transitions
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "source": "DRAFT",
    "target": "REVIEW",
    "event": "pending",
    "condition": ""
  },
  "code": "pending"
}
HTTP 200

# crm_quote auto
PUT {{base_url}}/api/forms/{{crm_quote}}/state/transitions
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "source": "DRAFT",
    "target": "APPROVED",
    "event": "approve",
    "condition": "review_required == \"N\""
  },
  "code": "auto"
}
HTTP 200

# crm_quote approve
PUT {{base_url}}/api/forms/{{crm_quote}}/state/transitions
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "source": "REVIEW",
    "target": "APPROVED",
    "event": "approve",
    "condition": ""
  },
  "code": "approve"
}
HTTP 200

# crm_quote reject
PUT {{base_url}}/api/forms/{{crm_quote}}/state/transitions
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "source": "REVIEW",
    "target": "DRAFT",
    "event": "reject",
    "condition": ""
  },
  "code": "reject"
}
HTTP 200

# crm_quote withdraw
PUT {{base_url}}/api/forms/{{crm_quote}}/state/transitions
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "source": "REVIEW",
    "target": "DRAFT",
    "event": "withdraw",
    "condition": ""
  },
  "code": "withdraw"
}
HTTP 200

# crm_quote unsubmit
PUT {{base_url}}/api/forms/{{crm_quote}}/state/transitions
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "source": "APPROVED",
    "target": "DRAFT",
    "event": "unsubmit",
    "condition": ""
  },
  "code": "unsubmit"
}
HTTP 200

# crm_quote send
PUT {{base_url}}/api/forms/{{crm_quote}}/state/transitions
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "source": "APPROVED",
    "target": "SENT"
  },
  "code": "send"
}
HTTP 200

# crm_quote accepted
PUT {{base_url}}/api/forms/{{crm_quote}}/state/transitions
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "source": "SENT",
    "target": "ACCEPTED"
  },
  "code": "accepted"
}
HTTP 200

# crm_quote rejected
PUT {{base_url}}/api/forms/{{crm_quote}}/state/transitions
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "source": "SENT",
    "target": "REJECTED"
  },
  "code": "rejected"
}
HTTP 200

# crm_quote lock_review_account_id_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "REVIEW",
    "field": "account_id",
    "operation": "update",
    "child": ""
  },
  "code": "lock_review_account_id_update"
}
HTTP 200

# crm_quote lock_review_opportunity_id_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "REVIEW",
    "field": "opportunity_id",
    "operation": "update",
    "child": ""
  },
  "code": "lock_review_opportunity_id_update"
}
HTTP 200

# crm_quote lock_review_contact_id_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "REVIEW",
    "field": "contact_id",
    "operation": "update",
    "child": ""
  },
  "code": "lock_review_contact_id_update"
}
HTTP 200

# crm_quote lock_review_discount_pct_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "REVIEW",
    "field": "discount_pct",
    "operation": "update",
    "child": ""
  },
  "code": "lock_review_discount_pct_update"
}
HTTP 200

# crm_quote lock_review_tax_pct_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "REVIEW",
    "field": "tax_pct",
    "operation": "update",
    "child": ""
  },
  "code": "lock_review_tax_pct_update"
}
HTTP 200

# crm_quote lock_review_valid_until_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "REVIEW",
    "field": "valid_until",
    "operation": "update",
    "child": ""
  },
  "code": "lock_review_valid_until_update"
}
HTTP 200

# crm_quote lock_review_subtotal_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "REVIEW",
    "field": "subtotal",
    "operation": "update",
    "child": ""
  },
  "code": "lock_review_subtotal_update"
}
HTTP 200

# crm_quote lock_review_total_amount_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "REVIEW",
    "field": "total_amount",
    "operation": "update",
    "child": ""
  },
  "code": "lock_review_total_amount_update"
}
HTTP 200

# crm_quote lock_review_quote_id_insert
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "REVIEW",
    "field": "quote_id",
    "operation": "insert",
    "child": "crm_quote_line"
  },
  "code": "lock_review_quote_id_insert"
}
HTTP 200

# crm_quote lock_review_quote_id_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "REVIEW",
    "field": "quote_id",
    "operation": "update",
    "child": "crm_quote_line"
  },
  "code": "lock_review_quote_id_update"
}
HTTP 200

# crm_quote lock_review_quote_id_delete
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "REVIEW",
    "field": "quote_id",
    "operation": "delete",
    "child": "crm_quote_line"
  },
  "code": "lock_review_quote_id_delete"
}
HTTP 200

# crm_quote lock_approved_account_id_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "APPROVED",
    "field": "account_id",
    "operation": "update",
    "child": ""
  },
  "code": "lock_approved_account_id_update"
}
HTTP 200

# crm_quote lock_approved_opportunity_id_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "APPROVED",
    "field": "opportunity_id",
    "operation": "update",
    "child": ""
  },
  "code": "lock_approved_opportunity_id_update"
}
HTTP 200

# crm_quote lock_approved_contact_id_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "APPROVED",
    "field": "contact_id",
    "operation": "update",
    "child": ""
  },
  "code": "lock_approved_contact_id_update"
}
HTTP 200

# crm_quote lock_approved_discount_pct_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "APPROVED",
    "field": "discount_pct",
    "operation": "update",
    "child": ""
  },
  "code": "lock_approved_discount_pct_update"
}
HTTP 200

# crm_quote lock_approved_tax_pct_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "APPROVED",
    "field": "tax_pct",
    "operation": "update",
    "child": ""
  },
  "code": "lock_approved_tax_pct_update"
}
HTTP 200

# crm_quote lock_approved_valid_until_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "APPROVED",
    "field": "valid_until",
    "operation": "update",
    "child": ""
  },
  "code": "lock_approved_valid_until_update"
}
HTTP 200

# crm_quote lock_approved_subtotal_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "APPROVED",
    "field": "subtotal",
    "operation": "update",
    "child": ""
  },
  "code": "lock_approved_subtotal_update"
}
HTTP 200

# crm_quote lock_approved_total_amount_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "APPROVED",
    "field": "total_amount",
    "operation": "update",
    "child": ""
  },
  "code": "lock_approved_total_amount_update"
}
HTTP 200

# crm_quote lock_approved_quote_id_insert
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "APPROVED",
    "field": "quote_id",
    "operation": "insert",
    "child": "crm_quote_line"
  },
  "code": "lock_approved_quote_id_insert"
}
HTTP 200

# crm_quote lock_approved_quote_id_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "APPROVED",
    "field": "quote_id",
    "operation": "update",
    "child": "crm_quote_line"
  },
  "code": "lock_approved_quote_id_update"
}
HTTP 200

# crm_quote lock_approved_quote_id_delete
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "APPROVED",
    "field": "quote_id",
    "operation": "delete",
    "child": "crm_quote_line"
  },
  "code": "lock_approved_quote_id_delete"
}
HTTP 200

# crm_quote lock_sent_account_id_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "SENT",
    "field": "account_id",
    "operation": "update",
    "child": ""
  },
  "code": "lock_sent_account_id_update"
}
HTTP 200

# crm_quote lock_sent_opportunity_id_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "SENT",
    "field": "opportunity_id",
    "operation": "update",
    "child": ""
  },
  "code": "lock_sent_opportunity_id_update"
}
HTTP 200

# crm_quote lock_sent_contact_id_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "SENT",
    "field": "contact_id",
    "operation": "update",
    "child": ""
  },
  "code": "lock_sent_contact_id_update"
}
HTTP 200

# crm_quote lock_sent_discount_pct_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "SENT",
    "field": "discount_pct",
    "operation": "update",
    "child": ""
  },
  "code": "lock_sent_discount_pct_update"
}
HTTP 200

# crm_quote lock_sent_tax_pct_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "SENT",
    "field": "tax_pct",
    "operation": "update",
    "child": ""
  },
  "code": "lock_sent_tax_pct_update"
}
HTTP 200

# crm_quote lock_sent_valid_until_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "SENT",
    "field": "valid_until",
    "operation": "update",
    "child": ""
  },
  "code": "lock_sent_valid_until_update"
}
HTTP 200

# crm_quote lock_sent_subtotal_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "SENT",
    "field": "subtotal",
    "operation": "update",
    "child": ""
  },
  "code": "lock_sent_subtotal_update"
}
HTTP 200

# crm_quote lock_sent_total_amount_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "SENT",
    "field": "total_amount",
    "operation": "update",
    "child": ""
  },
  "code": "lock_sent_total_amount_update"
}
HTTP 200

# crm_quote lock_sent_quote_id_insert
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "SENT",
    "field": "quote_id",
    "operation": "insert",
    "child": "crm_quote_line"
  },
  "code": "lock_sent_quote_id_insert"
}
HTTP 200

# crm_quote lock_sent_quote_id_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "SENT",
    "field": "quote_id",
    "operation": "update",
    "child": "crm_quote_line"
  },
  "code": "lock_sent_quote_id_update"
}
HTTP 200

# crm_quote lock_sent_quote_id_delete
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "SENT",
    "field": "quote_id",
    "operation": "delete",
    "child": "crm_quote_line"
  },
  "code": "lock_sent_quote_id_delete"
}
HTTP 200

# crm_quote lock_accepted_account_id_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "ACCEPTED",
    "field": "account_id",
    "operation": "update",
    "child": ""
  },
  "code": "lock_accepted_account_id_update"
}
HTTP 200

# crm_quote lock_accepted_opportunity_id_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "ACCEPTED",
    "field": "opportunity_id",
    "operation": "update",
    "child": ""
  },
  "code": "lock_accepted_opportunity_id_update"
}
HTTP 200

# crm_quote lock_accepted_contact_id_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "ACCEPTED",
    "field": "contact_id",
    "operation": "update",
    "child": ""
  },
  "code": "lock_accepted_contact_id_update"
}
HTTP 200

# crm_quote lock_accepted_discount_pct_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "ACCEPTED",
    "field": "discount_pct",
    "operation": "update",
    "child": ""
  },
  "code": "lock_accepted_discount_pct_update"
}
HTTP 200

# crm_quote lock_accepted_tax_pct_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "ACCEPTED",
    "field": "tax_pct",
    "operation": "update",
    "child": ""
  },
  "code": "lock_accepted_tax_pct_update"
}
HTTP 200

# crm_quote lock_accepted_valid_until_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "ACCEPTED",
    "field": "valid_until",
    "operation": "update",
    "child": ""
  },
  "code": "lock_accepted_valid_until_update"
}
HTTP 200

# crm_quote lock_accepted_subtotal_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "ACCEPTED",
    "field": "subtotal",
    "operation": "update",
    "child": ""
  },
  "code": "lock_accepted_subtotal_update"
}
HTTP 200

# crm_quote lock_accepted_total_amount_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "ACCEPTED",
    "field": "total_amount",
    "operation": "update",
    "child": ""
  },
  "code": "lock_accepted_total_amount_update"
}
HTTP 200

# crm_quote lock_accepted_quote_id_insert
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "ACCEPTED",
    "field": "quote_id",
    "operation": "insert",
    "child": "crm_quote_line"
  },
  "code": "lock_accepted_quote_id_insert"
}
HTTP 200

# crm_quote lock_accepted_quote_id_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "ACCEPTED",
    "field": "quote_id",
    "operation": "update",
    "child": "crm_quote_line"
  },
  "code": "lock_accepted_quote_id_update"
}
HTTP 200

# crm_quote lock_accepted_quote_id_delete
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "ACCEPTED",
    "field": "quote_id",
    "operation": "delete",
    "child": "crm_quote_line"
  },
  "code": "lock_accepted_quote_id_delete"
}
HTTP 200

# crm_quote lock_rejected_account_id_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "REJECTED",
    "field": "account_id",
    "operation": "update",
    "child": ""
  },
  "code": "lock_rejected_account_id_update"
}
HTTP 200

# crm_quote lock_rejected_opportunity_id_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "REJECTED",
    "field": "opportunity_id",
    "operation": "update",
    "child": ""
  },
  "code": "lock_rejected_opportunity_id_update"
}
HTTP 200

# crm_quote lock_rejected_contact_id_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "REJECTED",
    "field": "contact_id",
    "operation": "update",
    "child": ""
  },
  "code": "lock_rejected_contact_id_update"
}
HTTP 200

# crm_quote lock_rejected_discount_pct_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "REJECTED",
    "field": "discount_pct",
    "operation": "update",
    "child": ""
  },
  "code": "lock_rejected_discount_pct_update"
}
HTTP 200

# crm_quote lock_rejected_tax_pct_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "REJECTED",
    "field": "tax_pct",
    "operation": "update",
    "child": ""
  },
  "code": "lock_rejected_tax_pct_update"
}
HTTP 200

# crm_quote lock_rejected_valid_until_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "REJECTED",
    "field": "valid_until",
    "operation": "update",
    "child": ""
  },
  "code": "lock_rejected_valid_until_update"
}
HTTP 200

# crm_quote lock_rejected_subtotal_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "REJECTED",
    "field": "subtotal",
    "operation": "update",
    "child": ""
  },
  "code": "lock_rejected_subtotal_update"
}
HTTP 200

# crm_quote lock_rejected_total_amount_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "REJECTED",
    "field": "total_amount",
    "operation": "update",
    "child": ""
  },
  "code": "lock_rejected_total_amount_update"
}
HTTP 200

# crm_quote lock_rejected_quote_id_insert
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "REJECTED",
    "field": "quote_id",
    "operation": "insert",
    "child": "crm_quote_line"
  },
  "code": "lock_rejected_quote_id_insert"
}
HTTP 200

# crm_quote lock_rejected_quote_id_update
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "REJECTED",
    "field": "quote_id",
    "operation": "update",
    "child": "crm_quote_line"
  },
  "code": "lock_rejected_quote_id_update"
}
HTTP 200

# crm_quote lock_rejected_quote_id_delete
PUT {{base_url}}/api/forms/{{crm_quote}}/state/locks
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "state": "REJECTED",
    "field": "quote_id",
    "operation": "delete",
    "child": "crm_quote_line"
  },
  "code": "lock_rejected_quote_id_delete"
}
HTTP 200

# crm_task due_reminder
PUT {{base_url}}/api/forms/{{crm_task}}/time-rules
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "anchor_field": "due_at",
    "offset_field": "remind_hours",
    "unit": "hours",
    "before": true,
    "timezone": "Asia/Shanghai",
    "period": "once",
    "condition": "task_state != \"DONE\" && task_state != \"CANCELLED\"",
    "recipient": "assignee_id",
    "message": "计划活动即将到期（{record}）",
    "escalate_minutes": 1,
    "escalate_to": "team_id.manager_id"
  },
  "code": "due_reminder"
}
HTTP 200

# crm_contract due_reminder
PUT {{base_url}}/api/forms/{{crm_contract}}/time-rules
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "anchor_field": "end_on",
    "offset_field": "renew_days",
    "unit": "days",
    "before": true,
    "timezone": "Asia/Shanghai",
    "period": "once",
    "condition": "contract_state != \"TERMINATED\"",
    "recipient": "assignee_id",
    "message": "合同即将到期，请核对续约（{record}）"
  },
  "code": "due_reminder"
}
HTTP 200

# crm_payment_plan due_reminder
PUT {{base_url}}/api/forms/{{crm_payment_plan}}/time-rules
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "anchor_field": "due_on",
    "offset_field": "remind_days",
    "unit": "days",
    "before": true,
    "timezone": "Asia/Shanghai",
    "period": "once",
    "condition": "contract_id.contract_state == \"ACTIVE\" && received_amount < planned_amount",
    "recipient": "contract_id.assignee_id",
    "message": "回款期次即将到期（{record}）"
  },
  "code": "due_reminder"
}
HTTP 200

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

# 客户关系分析
POST {{base_url}}/api/data/re_v_cxtab_category
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "客户关系分析",
  "orderno": 70
}
HTTP 201
[Captures]
analysis_category: jsonpath "$.id"

# 销售漏斗
POST {{base_url}}/api/data/re_v_cxtab
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "销售漏斗",
  "sys_table_id": {{crm_opportunity}},
  "re_cxtab_category_id": {{analysis_category}},
  "sys_processqueue_id": {{report_queue}},
  "reporttype": "S",
  "ispublic": "Y"
}
HTTP 201
[Captures]
funnel: jsonpath "$.id"

# 销售漏斗 版本
GET {{base_url}}/api/e/config/templates/{{funnel}}/definition
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
funnel_v: jsonpath "$.revision"

# 销售漏斗 维度与度量
PUT {{base_url}}/api/e/config/templates/{{funnel}}/definition
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "revision": {{funnel_v}},
  "filters": [
    {
      "field": "CRM_OPPORTUNITY.ISACTIVE",
      "op": "eq",
      "values": [
        "Y"
      ]
    }
  ],
  "dimensions": [
    {
      "columnlink": "CRM_OPPORTUNITY.STAGE_ID",
      "description": "阶段",
      "position_": "V",
      "hidehtml": "N",
      "isactive": "Y",
      "ba_bucket": ""
    }
  ],
  "facts": [
    {
      "sys_column_id": {{crm_opportunity__expected_amount}},
      "description": "预计金额合计",
      "function_": "SUM",
      "valuename": "M0",
      "valueformat": "#0.00",
      "isactive": "Y"
    },
    {
      "sys_column_id": {{crm_opportunity__name}},
      "description": "商机名称计数",
      "function_": "COUNT",
      "valuename": "M1",
      "valueformat": "#0",
      "isactive": "Y"
    }
  ]
}
HTTP 200

# 成交分析
POST {{base_url}}/api/data/re_v_cxtab
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "成交分析",
  "sys_table_id": {{crm_contract}},
  "re_cxtab_category_id": {{analysis_category}},
  "sys_processqueue_id": {{report_queue}},
  "reporttype": "S",
  "ispublic": "Y"
}
HTTP 201
[Captures]
deals: jsonpath "$.id"

# 成交分析 版本
GET {{base_url}}/api/e/config/templates/{{deals}}/definition
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
deals_v: jsonpath "$.revision"

# 成交分析 维度与度量
PUT {{base_url}}/api/e/config/templates/{{deals}}/definition
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "revision": {{deals_v}},
  "filters": [
    {
      "field": "CRM_CONTRACT.ISACTIVE",
      "op": "eq",
      "values": [
        "Y"
      ]
    },
    {
      "field": "CRM_CONTRACT.CONTRACT_STATE",
      "op": "in",
      "values": [
        "ACTIVE",
        "COMPLETE"
      ]
    }
  ],
  "dimensions": [
    {
      "columnlink": "CRM_CONTRACT.SIGNED_ON",
      "description": "签订日",
      "position_": "V",
      "hidehtml": "N",
      "isactive": "Y",
      "ba_bucket": "month"
    },
    {
      "columnlink": "CRM_CONTRACT.ASSIGNEE_ID",
      "description": "负责人",
      "position_": "H",
      "hidehtml": "N",
      "isactive": "Y",
      "ba_bucket": ""
    }
  ],
  "facts": [
    {
      "sys_column_id": {{crm_contract__amount}},
      "description": "合同金额合计",
      "function_": "SUM",
      "valuename": "M0",
      "valueformat": "#0.00",
      "isactive": "Y"
    },
    {
      "sys_column_id": {{crm_contract__contract_no}},
      "description": "合同编号计数",
      "function_": "COUNT",
      "valuename": "M1",
      "valueformat": "#0",
      "isactive": "Y"
    }
  ]
}
HTTP 200

# 回款统计
POST {{base_url}}/api/data/re_v_cxtab
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "回款统计",
  "sys_table_id": {{crm_payment}},
  "re_cxtab_category_id": {{analysis_category}},
  "sys_processqueue_id": {{report_queue}},
  "reporttype": "S",
  "ispublic": "Y"
}
HTTP 201
[Captures]
payments: jsonpath "$.id"

# 回款统计 版本
GET {{base_url}}/api/e/config/templates/{{payments}}/definition
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
payments_v: jsonpath "$.revision"

# 回款统计 维度与度量
PUT {{base_url}}/api/e/config/templates/{{payments}}/definition
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "revision": {{payments_v}},
  "filters": [
    {
      "field": "CRM_PAYMENT.ISACTIVE",
      "op": "eq",
      "values": [
        "Y"
      ]
    }
  ],
  "dimensions": [
    {
      "columnlink": "CRM_PAYMENT.RECEIVED_ON",
      "description": "回款日期",
      "position_": "V",
      "hidehtml": "N",
      "isactive": "Y",
      "ba_bucket": "month"
    },
    {
      "columnlink": "CRM_PAYMENT.METHOD",
      "description": "回款方式",
      "position_": "H",
      "hidehtml": "N",
      "isactive": "Y",
      "ba_bucket": ""
    }
  ],
  "facts": [
    {
      "sys_column_id": {{crm_payment__amount}},
      "description": "实收金额合计",
      "function_": "SUM",
      "valuename": "M0",
      "valueformat": "#0.00",
      "isactive": "Y"
    },
    {
      "sys_column_id": {{crm_payment__payment_no}},
      "description": "回款流水号计数",
      "function_": "COUNT",
      "valuename": "M1",
      "valueformat": "#0",
      "isactive": "Y"
    }
  ]
}
HTTP 200

# 客户分布
POST {{base_url}}/api/data/re_v_cxtab
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "客户分布",
  "sys_table_id": {{crm_account}},
  "re_cxtab_category_id": {{analysis_category}},
  "sys_processqueue_id": {{report_queue}},
  "reporttype": "S",
  "ispublic": "Y"
}
HTTP 201
[Captures]
accounts: jsonpath "$.id"

# 客户分布 版本
GET {{base_url}}/api/e/config/templates/{{accounts}}/definition
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
accounts_v: jsonpath "$.revision"

# 客户分布 维度与度量
PUT {{base_url}}/api/e/config/templates/{{accounts}}/definition
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "revision": {{accounts_v}},
  "filters": [
    {
      "field": "CRM_ACCOUNT.ISACTIVE",
      "op": "eq",
      "values": [
        "Y"
      ]
    }
  ],
  "dimensions": [
    {
      "columnlink": "CRM_ACCOUNT.INDUSTRY",
      "description": "行业",
      "position_": "V",
      "hidehtml": "N",
      "isactive": "Y",
      "ba_bucket": ""
    },
    {
      "columnlink": "CRM_ACCOUNT.GRADE",
      "description": "客户级别",
      "position_": "H",
      "hidehtml": "N",
      "isactive": "Y",
      "ba_bucket": ""
    }
  ],
  "facts": [
    {
      "sys_column_id": {{crm_account__account_no}},
      "description": "客户编号计数",
      "function_": "COUNT",
      "valuename": "M0",
      "valueformat": "#0",
      "isactive": "Y"
    }
  ]
}
HTTP 200

# 市场活动成效
POST {{base_url}}/api/data/re_v_cxtab
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "市场活动成效",
  "sys_table_id": {{crm_campaign}},
  "re_cxtab_category_id": {{analysis_category}},
  "sys_processqueue_id": {{report_queue}},
  "reporttype": "S"
}
HTTP 201
[Captures]
campaigns: jsonpath "$.id"

# 市场活动成效 版本
GET {{base_url}}/api/e/config/templates/{{campaigns}}/definition
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
campaigns_v: jsonpath "$.revision"

# 市场活动成效 维度与度量
PUT {{base_url}}/api/e/config/templates/{{campaigns}}/definition
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "revision": {{campaigns_v}},
  "filters": [
    {
      "field": "CRM_CAMPAIGN.ISACTIVE",
      "op": "eq",
      "values": [
        "Y"
      ]
    }
  ],
  "dimensions": [
    {
      "columnlink": "CRM_CAMPAIGN.NAME",
      "description": "活动名称",
      "position_": "V",
      "hidehtml": "N",
      "isactive": "Y",
      "ba_bucket": ""
    }
  ],
  "facts": [
    {
      "sys_column_id": {{crm_campaign__budget}},
      "description": "预算合计",
      "function_": "SUM",
      "valuename": "M0",
      "valueformat": "#0.00",
      "isactive": "Y"
    },
    {
      "sys_column_id": {{crm_campaign__actual_cost}},
      "description": "实际投入合计",
      "function_": "SUM",
      "valuename": "M1",
      "valueformat": "#0.00",
      "isactive": "Y"
    },
    {
      "sys_column_id": {{crm_campaign__lead_count}},
      "description": "来源线索数合计",
      "function_": "SUM",
      "valuename": "M2",
      "valueformat": "#0.00",
      "isactive": "Y"
    },
    {
      "sys_column_id": {{crm_campaign__converted_count}},
      "description": "转化线索数合计",
      "function_": "SUM",
      "valuename": "M3",
      "valueformat": "#0.00",
      "isactive": "Y"
    },
    {
      "sys_column_id": {{crm_campaign__deal_amount}},
      "description": "归因签约额合计",
      "function_": "SUM",
      "valuename": "M4",
      "valueformat": "#0.00",
      "isactive": "Y"
    },
    {
      "valuename": "RATE",
      "description": "转化率 %",
      "userfact": "=100*M3/M2",
      "valueformat": "#0.00",
      "isactive": "Y"
    },
    {
      "valuename": "ROI",
      "description": "投入回报率 %",
      "userfact": "=100*(M4-M1)/M1",
      "valueformat": "#0.00",
      "isactive": "Y"
    }
  ]
}
HTTP 200

# CRM 工作清单
POST {{base_url}}/api/data/sys_listuiconf
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM 工作清单",
  "liststyle": "TABLE",
  "morestyle": "NONE",
  "columncount": 3,
  "pagesize": 10,
  "columnlengths": "180,120,100"
}
HTTP 201
[Captures]
portal_list: jsonpath "$.id"

# CRM 对象查看
POST {{base_url}}/api/data/sys_objuiconf
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM 对象查看",
  "tableparamname": "table",
  "pkparamname": "id",
  "cols": 2,
  "defaultaction": "VIEW"
}
HTTP 201
[Captures]
portal_object: jsonpath "$.id"

# 我的待办数据
POST {{base_url}}/api/data/sys_listdataconf
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "我的待办数据",
  "sys_table_id": {{crm_task}},
  "columnmasks": "4",
  "mainurl": "/object?table=crm_task&id=@ID@",
  "maintarget": "_self",
  "filter": "assignee_id=$USER_ID$ AND task_state='TODO' AND isactive='Y'",
  "orderbycolumn_id": {{crm_task__due_at}},
  "orderbyasc": "Y"
}
HTTP 201
[Captures]
todo_data: jsonpath "$.id"

# CRM 我的待办
POST {{base_url}}/api/data/sys_portal
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM 我的待办",
  "title": "我的待办",
  "dataconf_id": {{todo_data}},
  "listuiconf_id": {{portal_list}},
  "objuiconf_id": {{portal_object}}
}
HTTP 201
[Captures]
todo_list: jsonpath "$.id"

# 我的进行中活动数据
POST {{base_url}}/api/data/sys_listdataconf
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "我的进行中活动数据",
  "sys_table_id": {{crm_task}},
  "columnmasks": "4",
  "mainurl": "/object?table=crm_task&id=@ID@",
  "maintarget": "_self",
  "filter": "assignee_id=$USER_ID$ AND task_state='DOING' AND isactive='Y'",
  "orderbycolumn_id": {{crm_task__due_at}},
  "orderbyasc": "Y"
}
HTTP 201
[Captures]
doing_data: jsonpath "$.id"

# CRM 我的进行中活动
POST {{base_url}}/api/data/sys_portal
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM 我的进行中活动",
  "title": "我的进行中活动",
  "dataconf_id": {{doing_data}},
  "listuiconf_id": {{portal_list}},
  "objuiconf_id": {{portal_object}}
}
HTTP 201
[Captures]
doing_list: jsonpath "$.id"

# 回款计划（按到期日）数据
POST {{base_url}}/api/data/sys_listdataconf
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "回款计划（按到期日）数据",
  "sys_table_id": {{crm_payment_plan}},
  "columnmasks": "4",
  "mainurl": "/object?table=crm_payment_plan&id=@ID@",
  "maintarget": "_self",
  "filter": "isactive='Y'",
  "orderbycolumn_id": {{crm_payment_plan__due_on}},
  "orderbyasc": "Y"
}
HTTP 201
[Captures]
due_data: jsonpath "$.id"

# CRM 回款计划（按到期日）
POST {{base_url}}/api/data/sys_portal
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM 回款计划（按到期日）",
  "title": "回款计划（按到期日）",
  "dataconf_id": {{due_data}},
  "listuiconf_id": {{portal_list}},
  "objuiconf_id": {{portal_object}}
}
HTTP 201
[Captures]
due_list: jsonpath "$.id"

# crm_team claim_limit
PUT {{base_url}}/api/fields/{{crm_team__claim_limit}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "aggregate",
    "timing": "save",
    "source_form": "crm_pool_rule",
    "relation": "team_id",
    "aggregate": "MAX",
    "filter": "detail.isactive == \"Y\"",
    "source_field": "claim_cap"
  }
}
HTTP 200

# crm_quote active_lines
PUT {{base_url}}/api/fields/{{crm_quote__active_lines}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "aggregate",
    "timing": "save",
    "source_form": "crm_quote_line",
    "relation": "quote_id",
    "aggregate": "COUNT",
    "filter": "detail.isactive == \"Y\""
  }
}
HTTP 200

# crm_contract quote_deadline
PUT {{base_url}}/api/fields/{{crm_contract__quote_deadline}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "snapshot",
    "timing": "reference_change",
    "source_form": "crm_quote",
    "relation": "quote_id",
    "source_field": "valid_until",
    "allow_override": false
  }
}
HTTP 200

# crm_contract contract_state
PUT {{base_url}}/api/fields/{{crm_contract__contract_state}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "formula",
    "timing": "save",
    "expression": "choose(terminated_flag == \"Y\", \"TERMINATED\", choose(paid_amount == amount, \"COMPLETE\", \"ACTIVE\"))"
  }
}
HTTP 200

# CRM_TERMINATE
POST {{base_url}}/api/data/sys_action
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM_TERMINATE",
  "description": "终止合同",
  "sys_table_id": {{crm_contract}},
  "displaytype": "objbutton",
  "priority": 10,
  "actiontype": "managed",
  "saveobj": "force",
  "filter": "{\"kind\":\"predicate\",\"field\":\"contract_state\",\"op\":\"ne\",\"values\":[\"TERMINATED\"]}",
  "comments": "请确认执行此操作",
  "scripts": "api.update(api.record, {terminated_flag: \"Y\"}, {controlled: [\"terminated_flag\"]});",
  "managed_options": "{\"parameters\":[],\"permission\":\"delegate\"}"
}
HTTP 201
[Captures]
terminate: jsonpath "$.id"

# CRM_START_LEAD
POST {{base_url}}/api/data/sys_action
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM_START_LEAD",
  "description": "开始跟进",
  "sys_table_id": {{crm_lead}},
  "displaytype": "objbutton",
  "priority": 10,
  "actiontype": "managed",
  "saveobj": "force",
  "filter": "{\"kind\":\"predicate\",\"field\":\"lead_state\",\"op\":\"eq\",\"values\":[\"NEW\"]}",
  "scripts": "api.update(api.record, {lead_state: \"WORKING\"}, {controlled: [\"lead_state\"]});",
  "managed_options": "{\"parameters\":[]}"
}
HTTP 201
[Captures]
start_lead: jsonpath "$.id"

# CRM_INVALIDATE_LEAD
POST {{base_url}}/api/data/sys_action
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM_INVALIDATE_LEAD",
  "description": "作废线索",
  "sys_table_id": {{crm_lead}},
  "displaytype": "objbutton",
  "priority": 10,
  "actiontype": "managed",
  "saveobj": "force",
  "filter": "{\"kind\":\"predicate\",\"field\":\"lead_state\",\"op\":\"in\",\"values\":[\"NEW\",\"WORKING\"]}",
  "scripts": "api.update(api.record, {lead_state: \"INVALID\"}, {controlled: [\"lead_state\"]});",
  "managed_options": "{\"parameters\":[]}"
}
HTTP 201
[Captures]
invalidate_lead: jsonpath "$.id"

# CRM_CONVERT
POST {{base_url}}/api/data/sys_action
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM_CONVERT",
  "description": "转化线索",
  "sys_table_id": {{crm_lead}},
  "displaytype": "objbutton",
  "priority": 10,
  "actiontype": "managed",
  "saveobj": "force",
  "filter": "{\"kind\":\"predicate\",\"field\":\"lead_state\",\"op\":\"in\",\"values\":[\"NEW\",\"WORKING\"]}",
  "scripts": "let new_account;\nlet new_contact;\nlet new_opp;\nlet finish;\napi.update(api.record, {account_id: api.param(\"account\")}, {controlled: [\"account_id\"]});\nif (api.text(api.param(\"account\")) === \"\") {\n  new_account = api.create(\"crm_account\", {name: api.field(\"company_name\"), phone: api.field(\"mobile\"), email: api.field(\"email\"), team_id: api.field(\"team_id\"), assignee_id: api.field(\"assignee_id\"), source: api.field(\"source\"), campaign_id: api.field(\"campaign_id\")}, {controlled: [\"assignee_id\"]});\n}\nif (api.text(api.param(\"account\")) === \"\") {\n  api.update(api.record, {account_id: new_account.id}, {controlled: [\"account_id\"]});\n}\napi.update(api.record, {contact_id: api.param(\"contact\")}, {controlled: [\"contact_id\"]});\nif (api.text(api.param(\"contact\")) === \"\") {\n  new_contact = api.create(\"crm_contact\", {account_id: api.field(\"account_id\"), name: api.field(\"contact_name\"), mobile: api.field(\"mobile\"), email: api.field(\"email\")});\n}\nif (api.text(api.param(\"contact\")) === \"\") {\n  api.update(api.record, {contact_id: new_contact.id}, {controlled: [\"contact_id\"]});\n}\nif (api.text(api.param(\"make_opp\")) === \"Y\") {\n  new_opp = api.create(\"crm_opportunity\", {account_id: api.field(\"account_id\"), name: api.field(\"company_name\"), team_id: api.field(\"team_id\"), assignee_id: api.field(\"assignee_id\"), expected_on: api.param(\"expected\")});\n}\nif (api.text(api.param(\"make_opp\")) === \"Y\") {\n  api.update(api.record, {opportunity_id: new_opp.id}, {controlled: [\"opportunity_id\"]});\n}\nfinish = api.update(api.record, {lead_state: \"CONVERTED\", converted_at: api.field(\"modifieddate\")}, {controlled: [\"lead_state\", \"converted_at\"]});\nif (api.ids.length === 1) return {open: finish};",
  "managed_options": "{\"parameters\":[{\"key\":\"account\",\"label\":\"复用客户（留空新建）\",\"required\":false,\"table\":\"crm_account\"},{\"key\":\"contact\",\"label\":\"复用联系人（留空新建）\",\"required\":false,\"table\":\"crm_contact\"},{\"key\":\"make_opp\",\"label\":\"创建商机填 Y\",\"required\":false},{\"key\":\"expected\",\"label\":\"新商机预计成交日期\",\"required\":false}]}"
}
HTTP 201
[Captures]
convert: jsonpath "$.id"

# CRM_CLAIM
POST {{base_url}}/api/data/sys_action
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM_CLAIM",
  "description": "领取公海客户",
  "sys_table_id": {{crm_account}},
  "displaytype": "objbutton",
  "priority": 10,
  "actiontype": "managed",
  "saveobj": "force",
  "filter": "{\"kind\":\"predicate\",\"field\":\"assignee_id\",\"op\":\"isNull\"}",
  "scripts": "let membership;\nmembership = api.find(\"crm_team_member\", {team_id: api.field(\"team_id\"), member_id: api.param(\"recipient\"), isactive: \"Y\"});\napi.update(api.record, {assignee_id: api.get(membership, \"member_id\")}, {controlled: [\"assignee_id\"]});\napi.update(api.record, {assigned_at: api.field(\"modifieddate\")}, {controlled: [\"assigned_at\"]});",
  "managed_options": "{\"parameters\":[{\"key\":\"recipient\",\"label\":\"团队成员\",\"required\":true,\"table\":\"sys_users\"}],\"permission\":\"claim\"}"
}
HTTP 201
[Captures]
claim: jsonpath "$.id"

# CRM_CLAIM
POST {{base_url}}/api/data/sys_action
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM_CLAIM_LIST",
  "description": "领取公海客户",
  "sys_table_id": {{crm_account}},
  "displaytype": "listmenuitem",
  "priority": 10,
  "actiontype": "managed",
  "saveobj": "force",
  "filter": "{\"kind\":\"predicate\",\"field\":\"assignee_id\",\"op\":\"isNull\"}",
  "scripts": "let membership;\nmembership = api.find(\"crm_team_member\", {team_id: api.field(\"team_id\"), member_id: api.param(\"recipient\"), isactive: \"Y\"});\napi.update(api.record, {assignee_id: api.get(membership, \"member_id\")}, {controlled: [\"assignee_id\"]});\napi.update(api.record, {assigned_at: api.field(\"modifieddate\")}, {controlled: [\"assigned_at\"]});",
  "managed_options": "{\"parameters\":[{\"key\":\"recipient\",\"label\":\"团队成员\",\"required\":true,\"table\":\"sys_users\"}],\"permission\":\"claim\"}"
}
HTTP 201
[Captures]
claim_list: jsonpath "$.id"

# CRM_ASSIGN
POST {{base_url}}/api/data/sys_action
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM_ASSIGN",
  "description": "分配客户",
  "sys_table_id": {{crm_account}},
  "displaytype": "objbutton",
  "priority": 10,
  "actiontype": "managed",
  "saveobj": "force",
  "comments": "请确认执行此操作",
  "scripts": "let membership;\nmembership = api.find(\"crm_team_member\", {team_id: api.field(\"team_id\"), member_id: api.param(\"recipient\"), isactive: \"Y\"});\napi.update(api.record, {assignee_id: api.get(membership, \"member_id\")}, {controlled: [\"assignee_id\"]});\napi.update(api.record, {assigned_at: api.field(\"modifieddate\")}, {controlled: [\"assigned_at\"]});",
  "managed_options": "{\"parameters\":[{\"key\":\"recipient\",\"label\":\"团队成员\",\"required\":true,\"table\":\"sys_users\"}],\"permission\":\"assign\"}"
}
HTTP 201
[Captures]
assign: jsonpath "$.id"

# CRM_ASSIGN
POST {{base_url}}/api/data/sys_action
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM_ASSIGN_LIST",
  "description": "分配客户",
  "sys_table_id": {{crm_account}},
  "displaytype": "listmenuitem",
  "priority": 10,
  "actiontype": "managed",
  "saveobj": "force",
  "comments": "请确认执行此操作",
  "scripts": "let membership;\nmembership = api.find(\"crm_team_member\", {team_id: api.field(\"team_id\"), member_id: api.param(\"recipient\"), isactive: \"Y\"});\napi.update(api.record, {assignee_id: api.get(membership, \"member_id\")}, {controlled: [\"assignee_id\"]});\napi.update(api.record, {assigned_at: api.field(\"modifieddate\")}, {controlled: [\"assigned_at\"]});",
  "managed_options": "{\"parameters\":[{\"key\":\"recipient\",\"label\":\"团队成员\",\"required\":true,\"table\":\"sys_users\"}],\"permission\":\"assign\"}"
}
HTTP 201
[Captures]
assign_list: jsonpath "$.id"

# CRM 报价超额或超折扣审批
POST {{base_url}}/api/data/au_process
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM 报价超额或超折扣审批",
  "sys_table_id": {{crm_quote}},
  "priority": 10,
  "filterobj": "{\"review_required\":\"Y\"}"
}
HTTP 201
[Captures]
quote_process: jsonpath "$.id"

# 主管审批
POST {{base_url}}/api/data/au_phase
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "主管审批",
  "au_process_id": {{quote_process}},
  "orderno": 10,
  "permit_num": 1,
  "succ_action": "W",
  "fail_action": "R"
}
HTTP 201
[Captures]
quote_phase: jsonpath "$.id"

# quote_reviewer
POST {{base_url}}/api/data/au_phase_user
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "au_phase_id": {{quote_phase}},
  "sys_user_id": {{reviewer}}
}
HTTP 201
[Captures]
quote_reviewer: jsonpath "$.id"

# 客户默认视图
POST {{base_url}}/api/views/crm_account
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "mode": "create",
  "system_default": true,
  "view": {
    "name": "客户列表",
    "shared": true,
    "selections": [
      {
        "c": "CRM_ACCOUNT.ACCOUNT_NO",
        "d": "客户编号"
      },
      {
        "c": "CRM_ACCOUNT.NAME",
        "d": "客户名称"
      },
      {
        "c": "CRM_ACCOUNT.PARENT_ID",
        "d": "上级客户"
      },
      {
        "c": "CRM_ACCOUNT.SUMMARY_FLAG",
        "d": "汇总节点"
      },
      {
        "c": "CRM_ACCOUNT.INDUSTRY",
        "d": "行业"
      },
      {
        "c": "CRM_ACCOUNT.GRADE",
        "d": "客户级别"
      },
      {
        "c": "CRM_ACCOUNT.SOURCE",
        "d": "来源"
      },
      {
        "c": "CRM_ACCOUNT.CAMPAIGN_ID",
        "d": "来源市场活动"
      },
      {
        "c": "CRM_ACCOUNT.ASSIGNEE_ID",
        "d": "负责人"
      },
      {
        "c": "CRM_ACCOUNT.TEAM_ID",
        "d": "销售团队"
      },
      {
        "c": "CRM_ACCOUNT.PHONE",
        "d": "电话或手机"
      },
      {
        "c": "CRM_ACCOUNT.ACCOUNT_STATE",
        "d": "客户状态"
      },
      {
        "c": "CRM_ACCOUNT.LAST_FOLLOW_AT",
        "d": "最近跟进时间"
      }
    ],
    "conditions": [
      {
        "c": "CRM_ACCOUNT.ACCOUNT_NO",
        "d": "客户编号"
      },
      {
        "c": "CRM_ACCOUNT.NAME",
        "d": "客户名称"
      },
      {
        "c": "CRM_ACCOUNT.PARENT_ID",
        "d": "上级客户"
      },
      {
        "c": "CRM_ACCOUNT.INDUSTRY",
        "d": "行业"
      },
      {
        "c": "CRM_ACCOUNT.GRADE",
        "d": "客户级别"
      },
      {
        "c": "CRM_ACCOUNT.SOURCE",
        "d": "来源"
      },
      {
        "c": "CRM_ACCOUNT.CAMPAIGN_ID",
        "d": "来源市场活动"
      },
      {
        "c": "CRM_ACCOUNT.ASSIGNEE_ID",
        "d": "负责人"
      },
      {
        "c": "CRM_ACCOUNT.TEAM_ID",
        "d": "销售团队"
      },
      {
        "c": "CRM_ACCOUNT.PHONE",
        "d": "电话或手机"
      },
      {
        "c": "CRM_ACCOUNT.EMAIL",
        "d": "邮箱"
      },
      {
        "c": "CRM_ACCOUNT.ACCOUNT_STATE",
        "d": "客户状态"
      },
      {
        "c": "CRM_ACCOUNT.LAST_FOLLOW_AT",
        "d": "最近跟进时间"
      },
      {
        "c": "CRM_ACCOUNT.FIRST_DEAL_ON",
        "d": "首次成交日期"
      }
    ]
  }
}
HTTP 200

# 联系人默认视图
POST {{base_url}}/api/views/crm_contact
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "mode": "create",
  "system_default": true,
  "view": {
    "name": "联系人列表",
    "shared": true,
    "selections": [
      {
        "c": "CRM_CONTACT.NAME",
        "d": "姓名"
      },
      {
        "c": "CRM_CONTACT.ACCOUNT_ID",
        "d": "所属客户"
      },
      {
        "c": "CRM_CONTACT.JOB_TITLE",
        "d": "职务"
      },
      {
        "c": "CRM_CONTACT.MOBILE",
        "d": "手机"
      },
      {
        "c": "CRM_CONTACT.PRIMARY_FLAG",
        "d": "主要联系人"
      },
      {
        "c": "CRM_CONTACT.LAST_FOLLOW_AT",
        "d": "最近跟进时间"
      }
    ],
    "conditions": [
      {
        "c": "CRM_CONTACT.NAME",
        "d": "姓名"
      },
      {
        "c": "CRM_CONTACT.ACCOUNT_ID",
        "d": "所属客户"
      },
      {
        "c": "CRM_CONTACT.MOBILE",
        "d": "手机"
      },
      {
        "c": "CRM_CONTACT.EMAIL",
        "d": "邮箱"
      },
      {
        "c": "CRM_CONTACT.PRIMARY_FLAG",
        "d": "主要联系人"
      },
      {
        "c": "CRM_CONTACT.LAST_FOLLOW_AT",
        "d": "最近跟进时间"
      }
    ]
  }
}
HTTP 200

# 联系人偏好默认视图
POST {{base_url}}/api/views/crm_contact_pref
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "mode": "create",
  "system_default": true,
  "view": {
    "name": "联系人偏好列表",
    "shared": true,
    "selections": [
      {
        "c": "CRM_CONTACT_PREF.CONTACT_ID",
        "d": "联系人"
      },
      {
        "c": "CRM_CONTACT_PREF.CHANNEL",
        "d": "首选沟通渠道"
      }
    ],
    "conditions": []
  }
}
HTTP 200

# 客户公海规则默认视图
POST {{base_url}}/api/views/crm_pool_rule
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "mode": "create",
  "system_default": true,
  "view": {
    "name": "客户公海规则列表",
    "shared": true,
    "selections": [
      {
        "c": "CRM_POOL_RULE.NAME",
        "d": "规则名"
      },
      {
        "c": "CRM_POOL_RULE.TEAM_ID",
        "d": "适用团队"
      },
      {
        "c": "CRM_POOL_RULE.IDLE_DAYS",
        "d": "未跟进天数 N"
      },
      {
        "c": "CRM_POOL_RULE.NO_DEAL_DAYS",
        "d": "未成交天数 M"
      },
      {
        "c": "CRM_POOL_RULE.CLAIM_CAP",
        "d": "个人持有上限"
      }
    ],
    "conditions": [
      {
        "c": "CRM_POOL_RULE.NAME",
        "d": "规则名"
      },
      {
        "c": "CRM_POOL_RULE.TEAM_ID",
        "d": "适用团队"
      }
    ]
  }
}
HTTP 200

# 销售团队默认视图
POST {{base_url}}/api/views/crm_team
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "mode": "create",
  "system_default": true,
  "view": {
    "name": "销售团队列表",
    "shared": true,
    "selections": [
      {
        "c": "CRM_TEAM.CODE",
        "d": "团队编码"
      },
      {
        "c": "CRM_TEAM.NAME",
        "d": "团队名称"
      },
      {
        "c": "CRM_TEAM.MANAGER_ID",
        "d": "主管"
      }
    ],
    "conditions": [
      {
        "c": "CRM_TEAM.CODE",
        "d": "团队编码"
      },
      {
        "c": "CRM_TEAM.NAME",
        "d": "团队名称"
      },
      {
        "c": "CRM_TEAM.MANAGER_ID",
        "d": "主管"
      }
    ]
  }
}
HTTP 200

# 团队成员默认视图
POST {{base_url}}/api/views/crm_team_member
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "mode": "create",
  "system_default": true,
  "view": {
    "name": "团队成员列表",
    "shared": true,
    "selections": [
      {
        "c": "CRM_TEAM_MEMBER.TEAM_ID",
        "d": "销售团队"
      },
      {
        "c": "CRM_TEAM_MEMBER.MEMBER_ID",
        "d": "成员"
      }
    ],
    "conditions": [
      {
        "c": "CRM_TEAM_MEMBER.MEMBER_ID",
        "d": "成员"
      }
    ]
  }
}
HTTP 200

# 协作人默认视图
POST {{base_url}}/api/views/crm_collaborator
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "mode": "create",
  "system_default": true,
  "view": {
    "name": "协作人列表",
    "shared": true,
    "selections": [
      {
        "c": "CRM_COLLABORATOR.MEMBER_ID",
        "d": "协作用户"
      },
      {
        "c": "CRM_COLLABORATOR.ACCESS_LEVEL",
        "d": "权限"
      }
    ],
    "conditions": [
      {
        "c": "CRM_COLLABORATOR.ACCOUNT_ID",
        "d": "客户"
      },
      {
        "c": "CRM_COLLABORATOR.OPPORTUNITY_ID",
        "d": "商机"
      },
      {
        "c": "CRM_COLLABORATOR.CONTRACT_ID",
        "d": "合同"
      },
      {
        "c": "CRM_COLLABORATOR.MEMBER_ID",
        "d": "协作用户"
      },
      {
        "c": "CRM_COLLABORATOR.ACCESS_LEVEL",
        "d": "权限"
      }
    ]
  }
}
HTTP 200

# 市场活动默认视图
POST {{base_url}}/api/views/crm_campaign
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "mode": "create",
  "system_default": true,
  "view": {
    "name": "市场活动列表",
    "shared": true,
    "selections": [
      {
        "c": "CRM_CAMPAIGN.NAME",
        "d": "活动名称"
      },
      {
        "c": "CRM_CAMPAIGN.KIND",
        "d": "活动类型"
      },
      {
        "c": "CRM_CAMPAIGN.BUDGET",
        "d": "预算"
      },
      {
        "c": "CRM_CAMPAIGN.ACTUAL_COST",
        "d": "实际投入"
      },
      {
        "c": "CRM_CAMPAIGN.START_ON",
        "d": "开始日"
      },
      {
        "c": "CRM_CAMPAIGN.END_ON",
        "d": "结束日"
      },
      {
        "c": "CRM_CAMPAIGN.ASSIGNEE_ID",
        "d": "负责人"
      },
      {
        "c": "CRM_CAMPAIGN.LEAD_COUNT",
        "d": "来源线索数"
      },
      {
        "c": "CRM_CAMPAIGN.CONVERTED_COUNT",
        "d": "转化线索数"
      },
      {
        "c": "CRM_CAMPAIGN.DEAL_AMOUNT",
        "d": "归因签约额"
      },
      {
        "c": "CRM_CAMPAIGN.CONVERSION_RATE",
        "d": "转化率 %"
      },
      {
        "c": "CRM_CAMPAIGN.ROI_PCT",
        "d": "投入回报率 %"
      }
    ],
    "conditions": [
      {
        "c": "CRM_CAMPAIGN.NAME",
        "d": "活动名称"
      },
      {
        "c": "CRM_CAMPAIGN.KIND",
        "d": "活动类型"
      },
      {
        "c": "CRM_CAMPAIGN.START_ON",
        "d": "开始日"
      },
      {
        "c": "CRM_CAMPAIGN.END_ON",
        "d": "结束日"
      },
      {
        "c": "CRM_CAMPAIGN.ASSIGNEE_ID",
        "d": "负责人"
      }
    ]
  }
}
HTTP 200

# 线索默认视图
POST {{base_url}}/api/views/crm_lead
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "mode": "create",
  "system_default": true,
  "view": {
    "name": "线索列表",
    "shared": true,
    "selections": [
      {
        "c": "CRM_LEAD.LEAD_NO",
        "d": "线索编号"
      },
      {
        "c": "CRM_LEAD.COMPANY_NAME",
        "d": "公司名"
      },
      {
        "c": "CRM_LEAD.CONTACT_NAME",
        "d": "联系人"
      },
      {
        "c": "CRM_LEAD.MOBILE",
        "d": "手机"
      },
      {
        "c": "CRM_LEAD.SOURCE",
        "d": "线索来源"
      },
      {
        "c": "CRM_LEAD.CAMPAIGN_ID",
        "d": "来源市场活动"
      },
      {
        "c": "CRM_LEAD.LEAD_STATE",
        "d": "线索状态"
      },
      {
        "c": "CRM_LEAD.ASSIGNEE_ID",
        "d": "负责人"
      },
      {
        "c": "CRM_LEAD.TEAM_ID",
        "d": "销售团队"
      },
      {
        "c": "CRM_LEAD.NEXT_FOLLOW_AT",
        "d": "下次跟进时间"
      },
      {
        "c": "CRM_LEAD.LAST_FOLLOW_AT",
        "d": "最近跟进时间"
      }
    ],
    "conditions": [
      {
        "c": "CRM_LEAD.LEAD_NO",
        "d": "线索编号"
      },
      {
        "c": "CRM_LEAD.COMPANY_NAME",
        "d": "公司名"
      },
      {
        "c": "CRM_LEAD.MOBILE",
        "d": "手机"
      },
      {
        "c": "CRM_LEAD.EMAIL",
        "d": "邮箱"
      },
      {
        "c": "CRM_LEAD.SOURCE",
        "d": "线索来源"
      },
      {
        "c": "CRM_LEAD.CAMPAIGN_ID",
        "d": "来源市场活动"
      },
      {
        "c": "CRM_LEAD.LEAD_STATE",
        "d": "线索状态"
      },
      {
        "c": "CRM_LEAD.ASSIGNEE_ID",
        "d": "负责人"
      },
      {
        "c": "CRM_LEAD.TEAM_ID",
        "d": "销售团队"
      },
      {
        "c": "CRM_LEAD.NEXT_FOLLOW_AT",
        "d": "下次跟进时间"
      },
      {
        "c": "CRM_LEAD.ACCOUNT_ID",
        "d": "转化客户"
      },
      {
        "c": "CRM_LEAD.CONVERTED_AT",
        "d": "转化时间"
      }
    ]
  }
}
HTTP 200

# 商机默认视图
POST {{base_url}}/api/views/crm_opportunity
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "mode": "create",
  "system_default": true,
  "view": {
    "name": "商机列表",
    "shared": true,
    "selections": [
      {
        "c": "CRM_OPPORTUNITY.NAME",
        "d": "商机名称"
      },
      {
        "c": "CRM_OPPORTUNITY.ACCOUNT_ID",
        "d": "所属客户"
      },
      {
        "c": "CRM_OPPORTUNITY.STAGE_ID",
        "d": "阶段"
      },
      {
        "c": "CRM_OPPORTUNITY.PROBABILITY",
        "d": "赢单率 %"
      },
      {
        "c": "CRM_OPPORTUNITY.EXPECTED_AMOUNT",
        "d": "预计金额"
      },
      {
        "c": "CRM_OPPORTUNITY.EXPECTED_ON",
        "d": "预计成交日"
      },
      {
        "c": "CRM_OPPORTUNITY.ASSIGNEE_ID",
        "d": "负责人"
      },
      {
        "c": "CRM_OPPORTUNITY.TEAM_ID",
        "d": "销售团队"
      },
      {
        "c": "CRM_OPPORTUNITY.LAST_FOLLOW_AT",
        "d": "最近跟进时间"
      }
    ],
    "conditions": [
      {
        "c": "CRM_OPPORTUNITY.NAME",
        "d": "商机名称"
      },
      {
        "c": "CRM_OPPORTUNITY.ACCOUNT_ID",
        "d": "所属客户"
      },
      {
        "c": "CRM_OPPORTUNITY.STAGE_ID",
        "d": "阶段"
      },
      {
        "c": "CRM_OPPORTUNITY.EXPECTED_AMOUNT",
        "d": "预计金额"
      },
      {
        "c": "CRM_OPPORTUNITY.EXPECTED_ON",
        "d": "预计成交日"
      },
      {
        "c": "CRM_OPPORTUNITY.ASSIGNEE_ID",
        "d": "负责人"
      },
      {
        "c": "CRM_OPPORTUNITY.TEAM_ID",
        "d": "销售团队"
      },
      {
        "c": "CRM_OPPORTUNITY.LOSS_REASON",
        "d": "输单原因"
      },
      {
        "c": "CRM_OPPORTUNITY.COMPETITOR",
        "d": "竞争对手"
      },
      {
        "c": "CRM_OPPORTUNITY.CLOSED_ON",
        "d": "实际关闭日"
      }
    ]
  }
}
HTTP 200

# 商机阶段默认视图
POST {{base_url}}/api/views/crm_stage
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "mode": "create",
  "system_default": true,
  "view": {
    "name": "商机阶段列表",
    "shared": true,
    "selections": [
      {
        "c": "CRM_STAGE.CODE",
        "d": "阶段编码"
      },
      {
        "c": "CRM_STAGE.NAME",
        "d": "阶段名称"
      },
      {
        "c": "CRM_STAGE.SORT_NO",
        "d": "顺序"
      },
      {
        "c": "CRM_STAGE.PROBABILITY",
        "d": "默认赢单率 %"
      },
      {
        "c": "CRM_STAGE.TERMINAL_FLAG",
        "d": "终态"
      },
      {
        "c": "CRM_STAGE.WON_FLAG",
        "d": "赢单"
      }
    ],
    "conditions": [
      {
        "c": "CRM_STAGE.CODE",
        "d": "阶段编码"
      },
      {
        "c": "CRM_STAGE.NAME",
        "d": "阶段名称"
      },
      {
        "c": "CRM_STAGE.SORT_NO",
        "d": "顺序"
      },
      {
        "c": "CRM_STAGE.TERMINAL_FLAG",
        "d": "终态"
      },
      {
        "c": "CRM_STAGE.WON_FLAG",
        "d": "赢单"
      }
    ]
  }
}
HTTP 200

# 计划活动默认视图
POST {{base_url}}/api/views/crm_task
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "mode": "create",
  "system_default": true,
  "view": {
    "name": "计划活动列表",
    "shared": true,
    "selections": [
      {
        "c": "CRM_TASK.SUBJECT",
        "d": "主题"
      },
      {
        "c": "CRM_TASK.KIND",
        "d": "计划类型"
      },
      {
        "c": "CRM_TASK.ASSIGNEE_ID",
        "d": "负责人"
      },
      {
        "c": "CRM_TASK.TEAM_ID",
        "d": "责任团队"
      },
      {
        "c": "CRM_TASK.PLANNED_AT",
        "d": "计划开始"
      },
      {
        "c": "CRM_TASK.DUE_AT",
        "d": "截止时间"
      },
      {
        "c": "CRM_TASK.PRIORITY",
        "d": "优先级"
      },
      {
        "c": "CRM_TASK.TASK_STATE",
        "d": "活动状态"
      }
    ],
    "conditions": [
      {
        "c": "CRM_TASK.SUBJECT",
        "d": "主题"
      },
      {
        "c": "CRM_TASK.KIND",
        "d": "计划类型"
      },
      {
        "c": "CRM_TASK.ACCOUNT_ID",
        "d": "关联客户"
      },
      {
        "c": "CRM_TASK.CONTACT_ID",
        "d": "关联联系人"
      },
      {
        "c": "CRM_TASK.OPPORTUNITY_ID",
        "d": "关联商机"
      },
      {
        "c": "CRM_TASK.LEAD_ID",
        "d": "关联线索"
      },
      {
        "c": "CRM_TASK.ASSIGNEE_ID",
        "d": "负责人"
      },
      {
        "c": "CRM_TASK.TEAM_ID",
        "d": "责任团队"
      },
      {
        "c": "CRM_TASK.PLANNED_AT",
        "d": "计划开始"
      },
      {
        "c": "CRM_TASK.DUE_AT",
        "d": "截止时间"
      },
      {
        "c": "CRM_TASK.PRIORITY",
        "d": "优先级"
      },
      {
        "c": "CRM_TASK.TASK_STATE",
        "d": "活动状态"
      },
      {
        "c": "CRM_TASK.DONE_AT",
        "d": "完成时间"
      }
    ]
  }
}
HTTP 200

# 跟进记录默认视图
POST {{base_url}}/api/views/crm_activity
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "mode": "create",
  "system_default": true,
  "view": {
    "name": "跟进记录列表",
    "shared": true,
    "selections": [
      {
        "c": "CRM_ACTIVITY.SUBJECT",
        "d": "摘要"
      },
      {
        "c": "CRM_ACTIVITY.ASSIGNEE_ID",
        "d": "跟进人"
      },
      {
        "c": "CRM_ACTIVITY.CHANNEL",
        "d": "跟进方式"
      },
      {
        "c": "CRM_ACTIVITY.OCCURRED_AT",
        "d": "跟进时间"
      },
      {
        "c": "CRM_ACTIVITY.NEXT_FOLLOW_AT",
        "d": "下次跟进时间"
      }
    ],
    "conditions": [
      {
        "c": "CRM_ACTIVITY.SUBJECT",
        "d": "摘要"
      },
      {
        "c": "CRM_ACTIVITY.ACCOUNT_ID",
        "d": "关联客户"
      },
      {
        "c": "CRM_ACTIVITY.CONTACT_ID",
        "d": "关联联系人"
      },
      {
        "c": "CRM_ACTIVITY.OPPORTUNITY_ID",
        "d": "关联商机"
      },
      {
        "c": "CRM_ACTIVITY.LEAD_ID",
        "d": "关联线索"
      },
      {
        "c": "CRM_ACTIVITY.TASK_ID",
        "d": "来源计划活动"
      },
      {
        "c": "CRM_ACTIVITY.ASSIGNEE_ID",
        "d": "跟进人"
      },
      {
        "c": "CRM_ACTIVITY.CHANNEL",
        "d": "跟进方式"
      },
      {
        "c": "CRM_ACTIVITY.OCCURRED_AT",
        "d": "跟进时间"
      },
      {
        "c": "CRM_ACTIVITY.NEXT_FOLLOW_AT",
        "d": "下次跟进时间"
      }
    ]
  }
}
HTTP 200

# 产品分类默认视图
POST {{base_url}}/api/views/crm_product_category
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "mode": "create",
  "system_default": true,
  "view": {
    "name": "产品分类列表",
    "shared": true,
    "selections": [
      {
        "c": "CRM_PRODUCT_CATEGORY.CODE",
        "d": "分类编码"
      },
      {
        "c": "CRM_PRODUCT_CATEGORY.NAME",
        "d": "分类名称"
      },
      {
        "c": "CRM_PRODUCT_CATEGORY.PARENT_ID",
        "d": "上级分类"
      },
      {
        "c": "CRM_PRODUCT_CATEGORY.SUMMARY_FLAG",
        "d": "汇总节点"
      },
      {
        "c": "CRM_PRODUCT_CATEGORY.SORT_NO",
        "d": "显示顺序"
      }
    ],
    "conditions": [
      {
        "c": "CRM_PRODUCT_CATEGORY.CODE",
        "d": "分类编码"
      },
      {
        "c": "CRM_PRODUCT_CATEGORY.NAME",
        "d": "分类名称"
      },
      {
        "c": "CRM_PRODUCT_CATEGORY.PARENT_ID",
        "d": "上级分类"
      }
    ]
  }
}
HTTP 200

# 产品默认视图
POST {{base_url}}/api/views/crm_product
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "mode": "create",
  "system_default": true,
  "view": {
    "name": "产品列表",
    "shared": true,
    "selections": [
      {
        "c": "CRM_PRODUCT.CODE",
        "d": "产品编码"
      },
      {
        "c": "CRM_PRODUCT.NAME",
        "d": "产品名称"
      },
      {
        "c": "CRM_PRODUCT.CATEGORY_ID",
        "d": "分类"
      },
      {
        "c": "CRM_PRODUCT.UNIT",
        "d": "计量单位"
      },
      {
        "c": "CRM_PRODUCT.STANDARD_PRICE",
        "d": "标准价"
      },
      {
        "c": "CRM_PRODUCT.PRODUCT_STATE",
        "d": "销售状态"
      }
    ],
    "conditions": [
      {
        "c": "CRM_PRODUCT.CODE",
        "d": "产品编码"
      },
      {
        "c": "CRM_PRODUCT.NAME",
        "d": "产品名称"
      },
      {
        "c": "CRM_PRODUCT.CATEGORY_ID",
        "d": "分类"
      },
      {
        "c": "CRM_PRODUCT.PRODUCT_STATE",
        "d": "销售状态"
      }
    ]
  }
}
HTTP 200

# 报价单默认视图
POST {{base_url}}/api/views/crm_quote
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "mode": "create",
  "system_default": true,
  "view": {
    "name": "报价单列表",
    "shared": true,
    "selections": [
      {
        "c": "CRM_QUOTE.QUOTE_NO",
        "d": "报价编号"
      },
      {
        "c": "CRM_QUOTE.ACCOUNT_ID",
        "d": "客户"
      },
      {
        "c": "CRM_QUOTE.OPPORTUNITY_ID",
        "d": "商机"
      },
      {
        "c": "CRM_QUOTE.ASSIGNEE_ID",
        "d": "负责人"
      },
      {
        "c": "CRM_QUOTE.VALID_UNTIL",
        "d": "有效期至"
      },
      {
        "c": "CRM_QUOTE.QUOTE_STATE",
        "d": "报价状态"
      },
      {
        "c": "CRM_QUOTE.SUBTOTAL",
        "d": "行金额合计"
      },
      {
        "c": "CRM_QUOTE.DISCOUNT_PCT",
        "d": "整单折扣率 %"
      },
      {
        "c": "CRM_QUOTE.TAX_AMOUNT",
        "d": "税额"
      },
      {
        "c": "CRM_QUOTE.TOTAL_AMOUNT",
        "d": "含税总计"
      }
    ],
    "conditions": [
      {
        "c": "CRM_QUOTE.QUOTE_NO",
        "d": "报价编号"
      },
      {
        "c": "CRM_QUOTE.ACCOUNT_ID",
        "d": "客户"
      },
      {
        "c": "CRM_QUOTE.OPPORTUNITY_ID",
        "d": "商机"
      },
      {
        "c": "CRM_QUOTE.CONTACT_ID",
        "d": "联系人"
      },
      {
        "c": "CRM_QUOTE.ASSIGNEE_ID",
        "d": "负责人"
      },
      {
        "c": "CRM_QUOTE.VALID_UNTIL",
        "d": "有效期至"
      },
      {
        "c": "CRM_QUOTE.QUOTE_STATE",
        "d": "报价状态"
      },
      {
        "c": "CRM_QUOTE.TOTAL_AMOUNT",
        "d": "含税总计"
      },
      {
        "c": "CRM_QUOTE.SUPERSEDED_FLAG",
        "d": "已被替代"
      }
    ]
  }
}
HTTP 200

# 报价行默认视图
POST {{base_url}}/api/views/crm_quote_line
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "mode": "create",
  "system_default": true,
  "view": {
    "name": "报价行列表",
    "shared": true,
    "selections": [
      {
        "c": "CRM_QUOTE_LINE.QUOTE_ID",
        "d": "所属报价"
      },
      {
        "c": "CRM_QUOTE_LINE.LINE_NO",
        "d": "行号"
      },
      {
        "c": "CRM_QUOTE_LINE.PRODUCT_ID",
        "d": "产品"
      },
      {
        "c": "CRM_QUOTE_LINE.QUANTITY",
        "d": "数量"
      },
      {
        "c": "CRM_QUOTE_LINE.UNIT_PRICE",
        "d": "报价单价"
      },
      {
        "c": "CRM_QUOTE_LINE.DISCOUNT_PCT",
        "d": "行折扣率 %"
      },
      {
        "c": "CRM_QUOTE_LINE.LINE_AMOUNT",
        "d": "行金额"
      }
    ],
    "conditions": [
      {
        "c": "CRM_QUOTE_LINE.PRODUCT_ID",
        "d": "产品"
      }
    ]
  }
}
HTTP 200

# 合同默认视图
POST {{base_url}}/api/views/crm_contract
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "mode": "create",
  "system_default": true,
  "view": {
    "name": "合同列表",
    "shared": true,
    "selections": [
      {
        "c": "CRM_CONTRACT.CONTRACT_NO",
        "d": "合同编号"
      },
      {
        "c": "CRM_CONTRACT.NAME",
        "d": "合同名称"
      },
      {
        "c": "CRM_CONTRACT.ACCOUNT_ID",
        "d": "客户"
      },
      {
        "c": "CRM_CONTRACT.QUOTE_ID",
        "d": "来源报价"
      },
      {
        "c": "CRM_CONTRACT.ASSIGNEE_ID",
        "d": "负责人"
      },
      {
        "c": "CRM_CONTRACT.TEAM_ID",
        "d": "销售团队"
      },
      {
        "c": "CRM_CONTRACT.SIGNED_ON",
        "d": "签订日"
      },
      {
        "c": "CRM_CONTRACT.START_ON",
        "d": "起始日"
      },
      {
        "c": "CRM_CONTRACT.END_ON",
        "d": "终止日"
      },
      {
        "c": "CRM_CONTRACT.AMOUNT",
        "d": "合同金额"
      },
      {
        "c": "CRM_CONTRACT.PAID_AMOUNT",
        "d": "已回款"
      },
      {
        "c": "CRM_CONTRACT.UNPAID_AMOUNT",
        "d": "未回款"
      },
      {
        "c": "CRM_CONTRACT.CONTRACT_STATE",
        "d": "合同状态"
      }
    ],
    "conditions": [
      {
        "c": "CRM_CONTRACT.CONTRACT_NO",
        "d": "合同编号"
      },
      {
        "c": "CRM_CONTRACT.NAME",
        "d": "合同名称"
      },
      {
        "c": "CRM_CONTRACT.ACCOUNT_ID",
        "d": "客户"
      },
      {
        "c": "CRM_CONTRACT.QUOTE_ID",
        "d": "来源报价"
      },
      {
        "c": "CRM_CONTRACT.ASSIGNEE_ID",
        "d": "负责人"
      },
      {
        "c": "CRM_CONTRACT.TEAM_ID",
        "d": "销售团队"
      },
      {
        "c": "CRM_CONTRACT.SIGNED_ON",
        "d": "签订日"
      },
      {
        "c": "CRM_CONTRACT.END_ON",
        "d": "终止日"
      },
      {
        "c": "CRM_CONTRACT.AMOUNT",
        "d": "合同金额"
      },
      {
        "c": "CRM_CONTRACT.CONTRACT_STATE",
        "d": "合同状态"
      }
    ]
  }
}
HTTP 200

# 回款计划默认视图
POST {{base_url}}/api/views/crm_payment_plan
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "mode": "create",
  "system_default": true,
  "view": {
    "name": "回款计划列表",
    "shared": true,
    "selections": [
      {
        "c": "CRM_PAYMENT_PLAN.CONTRACT_ID",
        "d": "合同"
      },
      {
        "c": "CRM_PAYMENT_PLAN.INSTALLMENT_NO",
        "d": "期次"
      },
      {
        "c": "CRM_PAYMENT_PLAN.DUE_ON",
        "d": "计划回款日"
      },
      {
        "c": "CRM_PAYMENT_PLAN.PLANNED_AMOUNT",
        "d": "计划金额"
      },
      {
        "c": "CRM_PAYMENT_PLAN.RECEIVED_AMOUNT",
        "d": "本期已收"
      }
    ],
    "conditions": [
      {
        "c": "CRM_PAYMENT_PLAN.CONTRACT_ID",
        "d": "合同"
      },
      {
        "c": "CRM_PAYMENT_PLAN.INSTALLMENT_NO",
        "d": "期次"
      },
      {
        "c": "CRM_PAYMENT_PLAN.DUE_ON",
        "d": "计划回款日"
      }
    ]
  }
}
HTTP 200

# 回款记录默认视图
POST {{base_url}}/api/views/crm_payment
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "mode": "create",
  "system_default": true,
  "view": {
    "name": "回款记录列表",
    "shared": true,
    "selections": [
      {
        "c": "CRM_PAYMENT.PAYMENT_NO",
        "d": "回款流水号"
      },
      {
        "c": "CRM_PAYMENT.CONTRACT_ID",
        "d": "合同"
      },
      {
        "c": "CRM_PAYMENT.PLAN_ID",
        "d": "对应期次"
      },
      {
        "c": "CRM_PAYMENT.RECEIVED_ON",
        "d": "回款日期"
      },
      {
        "c": "CRM_PAYMENT.AMOUNT",
        "d": "实收金额"
      },
      {
        "c": "CRM_PAYMENT.METHOD",
        "d": "回款方式"
      }
    ],
    "conditions": [
      {
        "c": "CRM_PAYMENT.PAYMENT_NO",
        "d": "回款流水号"
      },
      {
        "c": "CRM_PAYMENT.CONTRACT_ID",
        "d": "合同"
      },
      {
        "c": "CRM_PAYMENT.PLAN_ID",
        "d": "对应期次"
      },
      {
        "c": "CRM_PAYMENT.RECEIVED_ON",
        "d": "回款日期"
      },
      {
        "c": "CRM_PAYMENT.AMOUNT",
        "d": "实收金额"
      },
      {
        "c": "CRM_PAYMENT.METHOD",
        "d": "回款方式"
      }
    ]
  }
}
HTTP 200

# 发票默认视图
POST {{base_url}}/api/views/crm_invoice
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "mode": "create",
  "system_default": true,
  "view": {
    "name": "发票列表",
    "shared": true,
    "selections": [
      {
        "c": "CRM_INVOICE.REQUEST_NO",
        "d": "开票申请号"
      },
      {
        "c": "CRM_INVOICE.CONTRACT_ID",
        "d": "合同"
      },
      {
        "c": "CRM_INVOICE.TITLE",
        "d": "发票抬头"
      },
      {
        "c": "CRM_INVOICE.AMOUNT",
        "d": "开票金额"
      },
      {
        "c": "CRM_INVOICE.INVOICE_STATE",
        "d": "开票状态"
      },
      {
        "c": "CRM_INVOICE.INVOICE_NO",
        "d": "实际票号"
      },
      {
        "c": "CRM_INVOICE.ISSUED_ON",
        "d": "开票日期"
      }
    ],
    "conditions": [
      {
        "c": "CRM_INVOICE.REQUEST_NO",
        "d": "开票申请号"
      },
      {
        "c": "CRM_INVOICE.CONTRACT_ID",
        "d": "合同"
      },
      {
        "c": "CRM_INVOICE.TITLE",
        "d": "发票抬头"
      },
      {
        "c": "CRM_INVOICE.TAX_NO",
        "d": "纳税人识别号"
      },
      {
        "c": "CRM_INVOICE.AMOUNT",
        "d": "开票金额"
      },
      {
        "c": "CRM_INVOICE.INVOICE_STATE",
        "d": "开票状态"
      },
      {
        "c": "CRM_INVOICE.INVOICE_NO",
        "d": "实际票号"
      },
      {
        "c": "CRM_INVOICE.ISSUED_ON",
        "d": "开票日期"
      }
    ]
  }
}
HTTP 200

# 服务工单默认视图
POST {{base_url}}/api/views/crm_service_case
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "mode": "create",
  "system_default": true,
  "view": {
    "name": "服务工单列表",
    "shared": true,
    "selections": [
      {
        "c": "CRM_SERVICE_CASE.CASE_NO",
        "d": "工单号"
      },
      {
        "c": "CRM_SERVICE_CASE.SUBJECT",
        "d": "问题摘要"
      },
      {
        "c": "CRM_SERVICE_CASE.ACCOUNT_ID",
        "d": "客户"
      },
      {
        "c": "CRM_SERVICE_CASE.PRIORITY",
        "d": "优先级"
      },
      {
        "c": "CRM_SERVICE_CASE.ASSIGNEE_ID",
        "d": "处理人"
      },
      {
        "c": "CRM_SERVICE_CASE.CASE_STATE",
        "d": "状态"
      }
    ],
    "conditions": [
      {
        "c": "CRM_SERVICE_CASE.CASE_NO",
        "d": "工单号"
      },
      {
        "c": "CRM_SERVICE_CASE.SUBJECT",
        "d": "问题摘要"
      },
      {
        "c": "CRM_SERVICE_CASE.ACCOUNT_ID",
        "d": "客户"
      },
      {
        "c": "CRM_SERVICE_CASE.CONTACT_ID",
        "d": "联系人"
      },
      {
        "c": "CRM_SERVICE_CASE.PRIORITY",
        "d": "优先级"
      },
      {
        "c": "CRM_SERVICE_CASE.ASSIGNEE_ID",
        "d": "处理人"
      },
      {
        "c": "CRM_SERVICE_CASE.CASE_STATE",
        "d": "状态"
      },
      {
        "c": "CRM_SERVICE_CASE.RESOLVED_AT",
        "d": "解决时间"
      }
    ]
  }
}
HTTP 200

# 公海客户
POST {{base_url}}/api/views/crm_account
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "mode": "create",
  "system_default": false,
  "view": {
    "name": "公海客户",
    "shared": true,
    "selections": [
      {
        "c": "CRM_ACCOUNT.ACCOUNT_NO",
        "d": "客户编号"
      },
      {
        "c": "CRM_ACCOUNT.NAME",
        "d": "客户名称"
      },
      {
        "c": "CRM_ACCOUNT.PARENT_ID",
        "d": "上级客户"
      },
      {
        "c": "CRM_ACCOUNT.SUMMARY_FLAG",
        "d": "汇总节点"
      },
      {
        "c": "CRM_ACCOUNT.INDUSTRY",
        "d": "行业"
      },
      {
        "c": "CRM_ACCOUNT.GRADE",
        "d": "客户级别"
      },
      {
        "c": "CRM_ACCOUNT.SOURCE",
        "d": "来源"
      },
      {
        "c": "CRM_ACCOUNT.CAMPAIGN_ID",
        "d": "来源市场活动"
      },
      {
        "c": "CRM_ACCOUNT.ASSIGNEE_ID",
        "d": "负责人"
      },
      {
        "c": "CRM_ACCOUNT.TEAM_ID",
        "d": "销售团队"
      },
      {
        "c": "CRM_ACCOUNT.PHONE",
        "d": "电话或手机"
      },
      {
        "c": "CRM_ACCOUNT.ACCOUNT_STATE",
        "d": "客户状态"
      },
      {
        "c": "CRM_ACCOUNT.LAST_FOLLOW_AT",
        "d": "最近跟进时间"
      }
    ],
    "conditions": [
      {
        "c": "CRM_ACCOUNT.ACCOUNT_NO",
        "d": "客户编号"
      },
      {
        "c": "CRM_ACCOUNT.NAME",
        "d": "客户名称"
      },
      {
        "c": "CRM_ACCOUNT.PARENT_ID",
        "d": "上级客户"
      },
      {
        "c": "CRM_ACCOUNT.INDUSTRY",
        "d": "行业"
      },
      {
        "c": "CRM_ACCOUNT.GRADE",
        "d": "客户级别"
      },
      {
        "c": "CRM_ACCOUNT.SOURCE",
        "d": "来源"
      },
      {
        "c": "CRM_ACCOUNT.CAMPAIGN_ID",
        "d": "来源市场活动"
      },
      {
        "c": "CRM_ACCOUNT.ASSIGNEE_ID",
        "d": "负责人"
      },
      {
        "c": "CRM_ACCOUNT.TEAM_ID",
        "d": "销售团队"
      },
      {
        "c": "CRM_ACCOUNT.PHONE",
        "d": "电话或手机"
      },
      {
        "c": "CRM_ACCOUNT.EMAIL",
        "d": "邮箱"
      },
      {
        "c": "CRM_ACCOUNT.ACCOUNT_STATE",
        "d": "客户状态"
      },
      {
        "c": "CRM_ACCOUNT.LAST_FOLLOW_AT",
        "d": "最近跟进时间"
      },
      {
        "c": "CRM_ACCOUNT.FIRST_DEAL_ON",
        "d": "首次成交日期"
      }
    ],
    "defaults": {
      "assignee_id": {
        "input": "is null"
      }
    }
  }
}
HTTP 200

# CRM_RELEASE
POST {{base_url}}/api/data/sys_action
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM_RELEASE",
  "description": "退回公海",
  "sys_table_id": {{crm_account}},
  "displaytype": "objbutton",
  "priority": 10,
  "actiontype": "managed",
  "saveobj": "force",
  "filter": "{\"kind\":\"and\",\"terms\":[{\"kind\":\"predicate\",\"field\":\"assignee_id\",\"op\":\"notNull\"},{\"kind\":\"predicate\",\"field\":\"active_collaborators\",\"op\":\"eq\",\"values\":[0]},{\"kind\":\"predicate\",\"field\":\"first_deal_on\",\"op\":\"isNull\"}]}",
  "comments": "确认退回公海？",
  "scripts": "api.update(api.record, {assignee_id: \"\"}, {controlled: [\"assignee_id\"]});",
  "managed_options": "{\"parameters\":[],\"permission\":\"delegate\"}"
}
HTTP 201
[Captures]
release: jsonpath "$.id"

# crm_account active_collaborators
PUT {{base_url}}/api/fields/{{crm_account__active_collaborators}}/calculation
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "definition": {
    "mode": "aggregate",
    "timing": "save",
    "source_form": "crm_collaborator",
    "relation": "account_id",
    "aggregate": "COUNT",
    "filter": "detail.isactive == \"Y\""
  }
}
HTTP 200

# CRM_LOSE_ACCOUNT
POST {{base_url}}/api/data/sys_action
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM_LOSE_ACCOUNT",
  "description": "标记流失",
  "sys_table_id": {{crm_account}},
  "displaytype": "objbutton",
  "priority": 10,
  "actiontype": "managed",
  "saveobj": "force",
  "filter": "{\"kind\":\"and\",\"terms\":[{\"kind\":\"predicate\",\"field\":\"account_state\",\"op\":\"eq\",\"values\":[\"PROSPECT\"]},{\"kind\":\"predicate\",\"field\":\"first_deal_on\",\"op\":\"isNull\"}]}",
  "scripts": "api.update(api.record, {account_state: \"LOST\"}, {controlled: [\"account_state\"]});",
  "managed_options": "{\"parameters\":[]}"
}
HTTP 201
[Captures]
lose_account: jsonpath "$.id"

# CRM_REOPEN_ACCOUNT
POST {{base_url}}/api/data/sys_action
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM_REOPEN_ACCOUNT",
  "description": "重新培育",
  "sys_table_id": {{crm_account}},
  "displaytype": "objbutton",
  "priority": 10,
  "actiontype": "managed",
  "saveobj": "force",
  "filter": "{\"kind\":\"and\",\"terms\":[{\"kind\":\"predicate\",\"field\":\"account_state\",\"op\":\"eq\",\"values\":[\"LOST\"]},{\"kind\":\"predicate\",\"field\":\"first_deal_on\",\"op\":\"isNull\"}]}",
  "scripts": "api.update(api.record, {account_state: \"PROSPECT\"}, {controlled: [\"account_state\"]});",
  "managed_options": "{\"parameters\":[]}"
}
HTTP 201
[Captures]
reopen_account: jsonpath "$.id"

# CRM_WON_ACCOUNT
POST {{base_url}}/api/data/sys_action
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM_WON_ACCOUNT",
  "description": "确认成交",
  "sys_table_id": {{crm_account}},
  "displaytype": "objbutton",
  "priority": 10,
  "actiontype": "managed",
  "saveobj": "force",
  "filter": "{\"kind\":\"and\",\"terms\":[{\"kind\":\"predicate\",\"field\":\"account_state\",\"op\":\"in\",\"values\":[\"PROSPECT\",\"LOST\"]},{\"kind\":\"predicate\",\"field\":\"first_deal_on\",\"op\":\"notNull\"}]}",
  "scripts": "api.update(api.record, {account_state: \"WON\"}, {controlled: [\"account_state\"]});",
  "managed_options": "{\"parameters\":[]}"
}
HTTP 201
[Captures]
won_account: jsonpath "$.id"

# 新报价行仅选择在售产品
PATCH {{base_url}}/api/data/sys_column/{{crm_quote_line__product_id}}
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "show_comments": "N",
  "ondelete": "NOACTION",
  "filter": "crm_product.product_state='ON'"
}
HTTP 200

# 发布 CRM 配置
POST {{base_url}}/api/b/commands/RELOAD_SCHEMA
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "confirmed": true
}
HTTP 200

# CRM 销售漏斗
POST {{base_url}}/api/data/sys_directory
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM 销售漏斗",
  "description": "销售漏斗",
  "sys_tablecategory_id": {{analysis_category_id}},
  "url": "report:{{funnel}}?template=1"
}
HTTP 201
[Captures]
funnel_entry: jsonpath "$.id"

# CRM 成交分析
POST {{base_url}}/api/data/sys_directory
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM 成交分析",
  "description": "成交分析",
  "sys_tablecategory_id": {{analysis_category_id}},
  "url": "report:{{deals}}?template=1"
}
HTTP 201
[Captures]
deals_entry: jsonpath "$.id"

# CRM 回款统计
POST {{base_url}}/api/data/sys_directory
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM 回款统计",
  "description": "回款统计",
  "sys_tablecategory_id": {{analysis_category_id}},
  "url": "report:{{payments}}?template=1"
}
HTTP 201
[Captures]
payments_entry: jsonpath "$.id"

# CRM 客户分布
POST {{base_url}}/api/data/sys_directory
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM 客户分布",
  "description": "客户分布",
  "sys_tablecategory_id": {{analysis_category_id}},
  "url": "report:{{accounts}}?template=1"
}
HTTP 201
[Captures]
accounts_entry: jsonpath "$.id"

# CRM 市场活动成效
POST {{base_url}}/api/data/sys_directory
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "name": "CRM 市场活动成效",
  "description": "市场活动成效",
  "sys_tablecategory_id": {{analysis_category_id}},
  "url": "report:{{campaigns}}?template=1"
}
HTTP 201
[Captures]
campaigns_entry: jsonpath "$.id"

# 发布分析菜单
POST {{base_url}}/api/b/commands/RELOAD_SCHEMA
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "confirmed": true
}
HTTP 200

# 主管字段等级
PUT {{base_url}}/api/b/groups/{{manager_role}}/grade
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "grade": 10
}
HTTP 200

# grade_product_cost_price
POST {{base_url}}/api/data/sys_columnsgrade
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "sys_table_id": {{crm_product}},
  "sys_column_id": {{crm_product__cost_price}},
  "sgrade": 10
}
HTTP 201
[Captures]
grade_product_cost_price: jsonpath "$.id"

# grade_campaign_deal_amount
POST {{base_url}}/api/data/sys_columnsgrade
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "sys_table_id": {{crm_campaign}},
  "sys_column_id": {{crm_campaign__deal_amount}},
  "sgrade": 20
}
HTTP 201
[Captures]
grade_campaign_deal_amount: jsonpath "$.id"

# grade_campaign_lead_count
POST {{base_url}}/api/data/sys_columnsgrade
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "sys_table_id": {{crm_campaign}},
  "sys_column_id": {{crm_campaign__lead_count}},
  "sgrade": 20
}
HTTP 201
[Captures]
grade_campaign_lead_count: jsonpath "$.id"

# grade_campaign_converted_count
POST {{base_url}}/api/data/sys_columnsgrade
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "sys_table_id": {{crm_campaign}},
  "sys_column_id": {{crm_campaign__converted_count}},
  "sgrade": 20
}
HTTP 201
[Captures]
grade_campaign_converted_count: jsonpath "$.id"

# grade_campaign_roi_pct
POST {{base_url}}/api/data/sys_columnsgrade
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "sys_table_id": {{crm_campaign}},
  "sys_column_id": {{crm_campaign__roi_pct}},
  "sgrade": 20
}
HTTP 201
[Captures]
grade_campaign_roi_pct: jsonpath "$.id"

# grade_campaign_conversion_rate
POST {{base_url}}/api/data/sys_columnsgrade
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "sys_table_id": {{crm_campaign}},
  "sys_column_id": {{crm_campaign__conversion_rate}},
  "sgrade": 20
}
HTTP 201
[Captures]
grade_campaign_conversion_rate: jsonpath "$.id"

# grade_account_signed_amount
POST {{base_url}}/api/data/sys_columnsgrade
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "sys_table_id": {{crm_account}},
  "sys_column_id": {{crm_account__signed_amount}},
  "sgrade": 20
}
HTTP 201
[Captures]
grade_account_signed_amount: jsonpath "$.id"

# 发布字段等级
POST {{base_url}}/api/b/commands/RELOAD_SCHEMA
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "confirmed": true
}
HTTP 200

# admin 读取目录与权限版本
GET {{base_url}}/api/b/groups/{{admin_role}}/permissions
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
admin_policy: jsonpath "$.version"
admin_dir_account: jsonpath "$.rows[?(@.table == 'crm_account')].directory_id" nth 0
admin_dir_contract: jsonpath "$.rows[?(@.table == 'crm_contract')].directory_id" nth 0
admin_dir_lead: jsonpath "$.rows[?(@.table == 'crm_lead')].directory_id" nth 0
admin_dir_quote: jsonpath "$.rows[?(@.table == 'crm_quote')].directory_id" nth 0

# admin 保存目录授权
PUT {{base_url}}/api/b/groups/{{admin_role}}/permissions
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "version": {{admin_policy}},
  "changes": [
    {
      "directory_id": {{accounts_entry}},
      "permission": 1
    },
    {
      "directory_id": {{payments_entry}},
      "permission": 1
    },
    {
      "directory_id": {{deals_entry}},
      "permission": 1
    },
    {
      "directory_id": {{funnel_entry}},
      "permission": 1
    },
    {
      "directory_id": {{campaigns_entry}},
      "permission": 1
    },
    {
      "directory_id": {{admin_dir_account}},
      "permission": 19,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "modify",
              "create",
              "delegate",
              "assign",
              "claim"
            ],
            "condition": {
              "kind": "true"
            },
            "path": []
          }
        ]
      }
    },
    {
      "directory_id": {{admin_dir_contract}},
      "permission": 19,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "modify",
              "create",
              "delegate",
              "assign",
              "claim"
            ],
            "condition": {
              "kind": "true"
            },
            "path": []
          }
        ]
      }
    },
    {
      "directory_id": {{admin_dir_lead}},
      "permission": 19,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "modify",
              "create",
              "delegate",
              "assign",
              "claim"
            ],
            "condition": {
              "kind": "true"
            },
            "path": []
          }
        ]
      }
    },
    {
      "directory_id": {{admin_dir_quote}},
      "permission": 31,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify",
              "submit",
              "unsubmit",
              "delegate"
            ],
            "condition": {
              "kind": "true"
            },
            "path": []
          }
        ]
      }
    }
  ]
}
HTTP 200

# sales 读取目录与权限版本
GET {{base_url}}/api/b/groups/{{sales_role}}/permissions
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
sales_policy: jsonpath "$.version"
dir_account: jsonpath "$.rows[?(@.table == 'crm_account')].directory_id" nth 0
dir_contact: jsonpath "$.rows[?(@.table == 'crm_contact')].directory_id" nth 0
dir_contact_pref: jsonpath "$.rows[?(@.table == 'crm_contact_pref')].directory_id" nth 0
dir_pool_rule: jsonpath "$.rows[?(@.table == 'crm_pool_rule')].directory_id" nth 0
dir_team: jsonpath "$.rows[?(@.table == 'crm_team')].directory_id" nth 0
dir_team_member: jsonpath "$.rows[?(@.table == 'crm_team_member')].directory_id" nth 0
dir_collaborator: jsonpath "$.rows[?(@.table == 'crm_collaborator')].directory_id" nth 0
dir_campaign: jsonpath "$.rows[?(@.table == 'crm_campaign')].directory_id" nth 0
dir_lead: jsonpath "$.rows[?(@.table == 'crm_lead')].directory_id" nth 0
dir_opportunity: jsonpath "$.rows[?(@.table == 'crm_opportunity')].directory_id" nth 0
dir_stage: jsonpath "$.rows[?(@.table == 'crm_stage')].directory_id" nth 0
dir_task: jsonpath "$.rows[?(@.table == 'crm_task')].directory_id" nth 0
dir_activity: jsonpath "$.rows[?(@.table == 'crm_activity')].directory_id" nth 0
dir_product_category: jsonpath "$.rows[?(@.table == 'crm_product_category')].directory_id" nth 0
dir_product: jsonpath "$.rows[?(@.table == 'crm_product')].directory_id" nth 0
dir_quote: jsonpath "$.rows[?(@.table == 'crm_quote')].directory_id" nth 0
dir_quote_line: jsonpath "$.rows[?(@.table == 'crm_quote_line')].directory_id" nth 0
dir_contract: jsonpath "$.rows[?(@.table == 'crm_contract')].directory_id" nth 0
dir_payment_plan: jsonpath "$.rows[?(@.table == 'crm_payment_plan')].directory_id" nth 0
dir_payment: jsonpath "$.rows[?(@.table == 'crm_payment')].directory_id" nth 0
dir_invoice: jsonpath "$.rows[?(@.table == 'crm_invoice')].directory_id" nth 0
dir_service_case: jsonpath "$.rows[?(@.table == 'crm_service_case')].directory_id" nth 0
report_directory: jsonpath "$.rows[?(@.table == 're_v_cxtab')].directory_id" nth 0
report_category_directory: jsonpath "$.rows[?(@.table == 're_v_cxtab_category')].directory_id" nth 0

# sales 保存目录授权
PUT {{base_url}}/api/b/groups/{{sales_role}}/permissions
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "version": {{sales_policy}},
  "changes": [
    {
      "directory_id": {{accounts_entry}},
      "permission": 1
    },
    {
      "directory_id": {{payments_entry}},
      "permission": 1
    },
    {
      "directory_id": {{deals_entry}},
      "permission": 1
    },
    {
      "directory_id": {{funnel_entry}},
      "permission": 1
    },
    {
      "directory_id": {{dir_account}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": []
          },
          {
            "operations": [
              "query"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_collaborator",
                "direction": "reverse",
                "field": "account_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "access_level",
                      "op": "in",
                      "values": [
                        "READ",
                        "WRITE"
                      ]
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "modify"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_collaborator",
                "direction": "reverse",
                "field": "account_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "access_level",
                      "op": "in",
                      "values": [
                        "WRITE"
                      ]
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "query"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "isNull"
            },
            "path": [
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team_member",
                "direction": "reverse",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "claim"
            ],
            "condition": {
              "kind": "or",
              "terms": [
                {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "isNull"
                },
                {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "eq",
                  "context": "userId"
                }
              ]
            },
            "path": [
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team_member",
                "direction": "reverse",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_contact}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "eq",
                  "context": "userId"
                }
              }
            ]
          },
          {
            "operations": [
              "query"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_collaborator",
                "direction": "reverse",
                "field": "account_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "access_level",
                      "op": "in",
                      "values": [
                        "READ",
                        "WRITE"
                      ]
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "modify",
              "create"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_collaborator",
                "direction": "reverse",
                "field": "account_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "access_level",
                      "op": "in",
                      "values": [
                        "WRITE"
                      ]
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "query"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "isNull"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team_member",
                "direction": "reverse",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_contact_pref}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_contact",
                "direction": "forward",
                "field": "contact_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "eq",
                  "context": "userId"
                }
              }
            ]
          },
          {
            "operations": [
              "query"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_contact",
                "direction": "forward",
                "field": "contact_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_collaborator",
                "direction": "reverse",
                "field": "account_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "access_level",
                      "op": "in",
                      "values": [
                        "READ",
                        "WRITE"
                      ]
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "modify",
              "create"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_contact",
                "direction": "forward",
                "field": "contact_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_collaborator",
                "direction": "reverse",
                "field": "account_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "access_level",
                      "op": "in",
                      "values": [
                        "WRITE"
                      ]
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "query"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_contact",
                "direction": "forward",
                "field": "contact_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "isNull"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team_member",
                "direction": "reverse",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_pool_rule}},
      "permission": 1,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team_member",
                "direction": "reverse",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_team}},
      "permission": 1,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_team_member",
                "direction": "reverse",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_team_member}},
      "permission": 1,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team_member",
                "direction": "reverse",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_collaborator}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query"
            ],
            "condition": {
              "kind": "predicate",
              "field": "member_id",
              "op": "eq",
              "context": "userId"
            },
            "path": []
          },
          {
            "operations": [
              "query",
              "create",
              "modify",
              "delegate"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "eq",
                  "context": "userId"
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify",
              "delegate"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_opportunity",
                "direction": "forward",
                "field": "opportunity_id",
                "condition": {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "eq",
                  "context": "userId"
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify",
              "delegate"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_contract",
                "direction": "forward",
                "field": "contract_id",
                "condition": {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "eq",
                  "context": "userId"
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_campaign}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query"
            ],
            "condition": {
              "kind": "predicate",
              "field": "isactive",
              "op": "eq",
              "values": [
                "Y"
              ]
            },
            "path": []
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": []
          }
        ]
      }
    },
    {
      "directory_id": {{dir_lead}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": []
          }
        ]
      }
    },
    {
      "directory_id": {{dir_opportunity}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": []
          },
          {
            "operations": [
              "query"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_collaborator",
                "direction": "reverse",
                "field": "opportunity_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "access_level",
                      "op": "in",
                      "values": [
                        "READ",
                        "WRITE"
                      ]
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "modify"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_collaborator",
                "direction": "reverse",
                "field": "opportunity_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "access_level",
                      "op": "in",
                      "values": [
                        "WRITE"
                      ]
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_stage}},
      "permission": 1,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query"
            ],
            "condition": {
              "kind": "true"
            },
            "path": []
          }
        ]
      }
    },
    {
      "directory_id": {{dir_task}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": [
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "eq",
                  "context": "userId"
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": [
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_collaborator",
                "direction": "reverse",
                "field": "account_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "access_level",
                      "op": "in",
                      "values": [
                        "READ",
                        "WRITE"
                      ]
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": [
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "isNull"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team_member",
                "direction": "reverse",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": [
              {
                "table": "crm_contact",
                "direction": "forward",
                "field": "contact_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "eq",
                  "context": "userId"
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": [
              {
                "table": "crm_contact",
                "direction": "forward",
                "field": "contact_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_collaborator",
                "direction": "reverse",
                "field": "account_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "access_level",
                      "op": "in",
                      "values": [
                        "READ",
                        "WRITE"
                      ]
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": [
              {
                "table": "crm_contact",
                "direction": "forward",
                "field": "contact_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "isNull"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team_member",
                "direction": "reverse",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": [
              {
                "table": "crm_lead",
                "direction": "forward",
                "field": "lead_id",
                "condition": {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "eq",
                  "context": "userId"
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": [
              {
                "table": "crm_opportunity",
                "direction": "forward",
                "field": "opportunity_id",
                "condition": {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "eq",
                  "context": "userId"
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": [
              {
                "table": "crm_opportunity",
                "direction": "forward",
                "field": "opportunity_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_collaborator",
                "direction": "reverse",
                "field": "opportunity_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "access_level",
                      "op": "in",
                      "values": [
                        "READ",
                        "WRITE"
                      ]
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_activity}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": [
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "eq",
                  "context": "userId"
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": [
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_collaborator",
                "direction": "reverse",
                "field": "account_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "access_level",
                      "op": "in",
                      "values": [
                        "READ",
                        "WRITE"
                      ]
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": [
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "isNull"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team_member",
                "direction": "reverse",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": [
              {
                "table": "crm_contact",
                "direction": "forward",
                "field": "contact_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "eq",
                  "context": "userId"
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": [
              {
                "table": "crm_contact",
                "direction": "forward",
                "field": "contact_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_collaborator",
                "direction": "reverse",
                "field": "account_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "access_level",
                      "op": "in",
                      "values": [
                        "READ",
                        "WRITE"
                      ]
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": [
              {
                "table": "crm_contact",
                "direction": "forward",
                "field": "contact_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "isNull"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team_member",
                "direction": "reverse",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": [
              {
                "table": "crm_lead",
                "direction": "forward",
                "field": "lead_id",
                "condition": {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "eq",
                  "context": "userId"
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": [
              {
                "table": "crm_opportunity",
                "direction": "forward",
                "field": "opportunity_id",
                "condition": {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "eq",
                  "context": "userId"
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": [
              {
                "table": "crm_opportunity",
                "direction": "forward",
                "field": "opportunity_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_collaborator",
                "direction": "reverse",
                "field": "opportunity_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "access_level",
                      "op": "in",
                      "values": [
                        "READ",
                        "WRITE"
                      ]
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_product_category}},
      "permission": 1,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query"
            ],
            "condition": {
              "kind": "true"
            },
            "path": []
          }
        ]
      }
    },
    {
      "directory_id": {{dir_product}},
      "permission": 1,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query"
            ],
            "condition": {
              "kind": "true"
            },
            "path": []
          }
        ]
      }
    },
    {
      "directory_id": {{dir_quote}},
      "permission": 7,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify",
              "submit",
              "unsubmit"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": []
          }
        ]
      }
    },
    {
      "directory_id": {{dir_quote_line}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify",
              "delete"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_quote",
                "direction": "forward",
                "field": "quote_id",
                "condition": {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "eq",
                  "context": "userId"
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_contract}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": []
          },
          {
            "operations": [
              "query"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_collaborator",
                "direction": "reverse",
                "field": "contract_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "access_level",
                      "op": "in",
                      "values": [
                        "READ",
                        "WRITE"
                      ]
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "modify"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_collaborator",
                "direction": "reverse",
                "field": "contract_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "access_level",
                      "op": "in",
                      "values": [
                        "WRITE"
                      ]
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_payment_plan}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_contract",
                "direction": "forward",
                "field": "contract_id",
                "condition": {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "eq",
                  "context": "userId"
                }
              }
            ]
          },
          {
            "operations": [
              "query"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_contract",
                "direction": "forward",
                "field": "contract_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_collaborator",
                "direction": "reverse",
                "field": "contract_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "access_level",
                      "op": "in",
                      "values": [
                        "READ",
                        "WRITE"
                      ]
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "modify",
              "create"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_contract",
                "direction": "forward",
                "field": "contract_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_collaborator",
                "direction": "reverse",
                "field": "contract_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "access_level",
                      "op": "in",
                      "values": [
                        "WRITE"
                      ]
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_payment}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_contract",
                "direction": "forward",
                "field": "contract_id",
                "condition": {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "eq",
                  "context": "userId"
                }
              }
            ]
          },
          {
            "operations": [
              "query"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_contract",
                "direction": "forward",
                "field": "contract_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_collaborator",
                "direction": "reverse",
                "field": "contract_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "access_level",
                      "op": "in",
                      "values": [
                        "READ",
                        "WRITE"
                      ]
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "modify",
              "create"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_contract",
                "direction": "forward",
                "field": "contract_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_collaborator",
                "direction": "reverse",
                "field": "contract_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "access_level",
                      "op": "in",
                      "values": [
                        "WRITE"
                      ]
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_invoice}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_contract",
                "direction": "forward",
                "field": "contract_id",
                "condition": {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "eq",
                  "context": "userId"
                }
              }
            ]
          },
          {
            "operations": [
              "query"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_contract",
                "direction": "forward",
                "field": "contract_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_collaborator",
                "direction": "reverse",
                "field": "contract_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "access_level",
                      "op": "in",
                      "values": [
                        "READ",
                        "WRITE"
                      ]
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "modify",
              "create"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_contract",
                "direction": "forward",
                "field": "contract_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_collaborator",
                "direction": "reverse",
                "field": "contract_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "access_level",
                      "op": "in",
                      "values": [
                        "WRITE"
                      ]
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_service_case}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": [
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "eq",
                  "context": "userId"
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": [
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_collaborator",
                "direction": "reverse",
                "field": "account_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "access_level",
                      "op": "in",
                      "values": [
                        "READ",
                        "WRITE"
                      ]
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": [
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "predicate",
                  "field": "assignee_id",
                  "op": "isNull"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team_member",
                "direction": "reverse",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "member_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{report_directory}},
      "permission": 1,
      "scope": {
        "kind": "predicate",
        "field": "id",
        "op": "in",
        "values": [
          {{accounts}},
          {{deals}},
          {{payments}},
          {{funnel}}
        ]
      }
    },
    {
      "directory_id": {{report_category_directory}},
      "permission": 1,
      "scope": {
        "kind": "predicate",
        "field": "id",
        "op": "eq",
        "values": [
          {{analysis_category}}
        ]
      }
    }
  ]
}
HTTP 200

# manager 读取目录与权限版本
GET {{base_url}}/api/b/groups/{{manager_role}}/permissions
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
[Captures]
manager_policy: jsonpath "$.version"
dir_account: jsonpath "$.rows[?(@.table == 'crm_account')].directory_id" nth 0
dir_contact: jsonpath "$.rows[?(@.table == 'crm_contact')].directory_id" nth 0
dir_contact_pref: jsonpath "$.rows[?(@.table == 'crm_contact_pref')].directory_id" nth 0
dir_pool_rule: jsonpath "$.rows[?(@.table == 'crm_pool_rule')].directory_id" nth 0
dir_team: jsonpath "$.rows[?(@.table == 'crm_team')].directory_id" nth 0
dir_team_member: jsonpath "$.rows[?(@.table == 'crm_team_member')].directory_id" nth 0
dir_collaborator: jsonpath "$.rows[?(@.table == 'crm_collaborator')].directory_id" nth 0
dir_campaign: jsonpath "$.rows[?(@.table == 'crm_campaign')].directory_id" nth 0
dir_lead: jsonpath "$.rows[?(@.table == 'crm_lead')].directory_id" nth 0
dir_opportunity: jsonpath "$.rows[?(@.table == 'crm_opportunity')].directory_id" nth 0
dir_stage: jsonpath "$.rows[?(@.table == 'crm_stage')].directory_id" nth 0
dir_task: jsonpath "$.rows[?(@.table == 'crm_task')].directory_id" nth 0
dir_activity: jsonpath "$.rows[?(@.table == 'crm_activity')].directory_id" nth 0
dir_product_category: jsonpath "$.rows[?(@.table == 'crm_product_category')].directory_id" nth 0
dir_product: jsonpath "$.rows[?(@.table == 'crm_product')].directory_id" nth 0
dir_quote: jsonpath "$.rows[?(@.table == 'crm_quote')].directory_id" nth 0
dir_quote_line: jsonpath "$.rows[?(@.table == 'crm_quote_line')].directory_id" nth 0
dir_contract: jsonpath "$.rows[?(@.table == 'crm_contract')].directory_id" nth 0
dir_payment_plan: jsonpath "$.rows[?(@.table == 'crm_payment_plan')].directory_id" nth 0
dir_payment: jsonpath "$.rows[?(@.table == 'crm_payment')].directory_id" nth 0
dir_invoice: jsonpath "$.rows[?(@.table == 'crm_invoice')].directory_id" nth 0
dir_service_case: jsonpath "$.rows[?(@.table == 'crm_service_case')].directory_id" nth 0
report_directory: jsonpath "$.rows[?(@.table == 're_v_cxtab')].directory_id" nth 0
report_category_directory: jsonpath "$.rows[?(@.table == 're_v_cxtab_category')].directory_id" nth 0

# manager 保存目录授权
PUT {{base_url}}/api/b/groups/{{manager_role}}/permissions
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "version": {{manager_policy}},
  "changes": [
    {
      "directory_id": {{accounts_entry}},
      "permission": 1
    },
    {
      "directory_id": {{payments_entry}},
      "permission": 1
    },
    {
      "directory_id": {{deals_entry}},
      "permission": 1
    },
    {
      "directory_id": {{funnel_entry}},
      "permission": 1
    },
    {
      "directory_id": {{dir_account}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify",
              "delegate",
              "assign"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "manager_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_contact}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "manager_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_contact_pref}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_contact",
                "direction": "forward",
                "field": "contact_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "manager_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_pool_rule}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "predicate",
                  "field": "manager_id",
                  "op": "eq",
                  "context": "userId"
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_team}},
      "permission": 1,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query"
            ],
            "condition": {
              "kind": "predicate",
              "field": "manager_id",
              "op": "eq",
              "context": "userId"
            },
            "path": []
          }
        ]
      }
    },
    {
      "directory_id": {{dir_team_member}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "predicate",
                  "field": "manager_id",
                  "op": "eq",
                  "context": "userId"
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_collaborator}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query"
            ],
            "condition": {
              "kind": "predicate",
              "field": "member_id",
              "op": "eq",
              "context": "userId"
            },
            "path": []
          },
          {
            "operations": [
              "query",
              "create",
              "modify",
              "delegate"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "predicate",
                  "field": "manager_id",
                  "op": "eq",
                  "context": "userId"
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify",
              "delegate"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_opportunity",
                "direction": "forward",
                "field": "opportunity_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "predicate",
                  "field": "manager_id",
                  "op": "eq",
                  "context": "userId"
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify",
              "delegate"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_contract",
                "direction": "forward",
                "field": "contract_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "predicate",
                  "field": "manager_id",
                  "op": "eq",
                  "context": "userId"
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_campaign}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query"
            ],
            "condition": {
              "kind": "predicate",
              "field": "isactive",
              "op": "eq",
              "values": [
                "Y"
              ]
            },
            "path": []
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "predicate",
              "field": "assignee_id",
              "op": "eq",
              "context": "userId"
            },
            "path": []
          }
        ]
      }
    },
    {
      "directory_id": {{dir_lead}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify",
              "delegate",
              "assign"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "manager_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_opportunity}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify",
              "delegate",
              "assign"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "manager_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_stage}},
      "permission": 1,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query"
            ],
            "condition": {
              "kind": "true"
            },
            "path": []
          }
        ]
      }
    },
    {
      "directory_id": {{dir_task}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "manager_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_contact",
                "direction": "forward",
                "field": "contact_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "manager_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_lead",
                "direction": "forward",
                "field": "lead_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "manager_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_opportunity",
                "direction": "forward",
                "field": "opportunity_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "manager_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_activity}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "manager_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_contact",
                "direction": "forward",
                "field": "contact_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "manager_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_lead",
                "direction": "forward",
                "field": "lead_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "manager_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          },
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_opportunity",
                "direction": "forward",
                "field": "opportunity_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "manager_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_product_category}},
      "permission": 1,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query"
            ],
            "condition": {
              "kind": "true"
            },
            "path": []
          }
        ]
      }
    },
    {
      "directory_id": {{dir_product}},
      "permission": 1,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query"
            ],
            "condition": {
              "kind": "true"
            },
            "path": []
          }
        ]
      }
    },
    {
      "directory_id": {{dir_quote}},
      "permission": 15,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify",
              "submit",
              "unsubmit",
              "delegate"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "predicate",
                  "field": "manager_id",
                  "op": "eq",
                  "context": "userId"
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_quote_line}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify",
              "delete"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_quote",
                "direction": "forward",
                "field": "quote_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "predicate",
                  "field": "manager_id",
                  "op": "eq",
                  "context": "userId"
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_contract}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify",
              "delegate",
              "assign"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "manager_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_payment_plan}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_contract",
                "direction": "forward",
                "field": "contract_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "manager_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_payment}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_contract",
                "direction": "forward",
                "field": "contract_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "manager_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_invoice}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_contract",
                "direction": "forward",
                "field": "contract_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "manager_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{dir_service_case}},
      "permission": 3,
      "relation_policy": {
        "enabled": true,
        "rules": [
          {
            "operations": [
              "query",
              "create",
              "modify"
            ],
            "condition": {
              "kind": "true"
            },
            "path": [
              {
                "table": "crm_account",
                "direction": "forward",
                "field": "account_id",
                "condition": {
                  "kind": "true"
                }
              },
              {
                "table": "crm_team",
                "direction": "forward",
                "field": "team_id",
                "condition": {
                  "kind": "and",
                  "terms": [
                    {
                      "kind": "predicate",
                      "field": "manager_id",
                      "op": "eq",
                      "context": "userId"
                    },
                    {
                      "kind": "predicate",
                      "field": "isactive",
                      "op": "eq",
                      "values": [
                        "Y"
                      ]
                    }
                  ]
                }
              }
            ]
          }
        ]
      }
    },
    {
      "directory_id": {{report_directory}},
      "permission": 1,
      "scope": {
        "kind": "predicate",
        "field": "id",
        "op": "in",
        "values": [
          {{accounts}},
          {{deals}},
          {{payments}},
          {{funnel}}
        ]
      }
    },
    {
      "directory_id": {{report_category_directory}},
      "permission": 1,
      "scope": {
        "kind": "predicate",
        "field": "id",
        "op": "eq",
        "values": [
          {{analysis_category}}
        ]
      }
    }
  ]
}
HTTP 200
