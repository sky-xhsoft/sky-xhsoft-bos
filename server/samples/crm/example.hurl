# 添加一条虚构的示例报价行
POST {{base_url}}/api/data/crm_quote_line
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
Content-Type: application/json
{
  "quote_id": {{draft_quote_id}},
  "product_id": {{example_product_id}},
  "line_no": {{unused_line_no}},
  "quantity": 2,
  "unit_price": 100,
  "discount_pct": 5
}
HTTP 201
[Captures]
example_line: jsonpath "$.id"

# 删除本次创建的示例报价行
DELETE {{base_url}}/api/data/crm_quote_line/{{example_line}}
Cookie: {{session_cookie}}
X-XHSKY-CSRF: {{csrf}}
HTTP 200
