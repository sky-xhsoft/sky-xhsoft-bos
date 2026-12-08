package crm_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"xh-sky/server/internal/app"
	"xh-sky/server/internal/packagebundle"
	"xh-sky/server/internal/testutil"
)

type sampleClient struct {
	app    *app.App
	cookie *http.Cookie
	csrf   string
}

func (c *sampleClient) request(t *testing.T, method, path, body string, status int) map[string]any {
	t.Helper()
	r := httptest.NewRequest(method, "/api"+path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if c.cookie != nil {
		r.AddCookie(c.cookie)
		r.Header.Set("X-XHSKY-CSRF", c.csrf)
	}
	w := httptest.NewRecorder()
	c.app.ServeHTTP(w, r)
	if w.Code != status {
		t.Fatalf("%s %s: HTTP %d, want %d: %s", method, path, w.Code, status, w.Body)
	}
	if path == "/login" {
		c.cookie = w.Result().Cookies()[0]
	}
	var result map[string]any
	decoder := json.NewDecoder(w.Body)
	decoder.UseNumber()
	if err := decoder.Decode(&result); err != nil {
		t.Fatal(method, path, err)
	}
	return result
}

var (
	variable = regexp.MustCompile(`\{\{([a-zA-Z0-9_]+)\}\}`)
	capture  = regexp.MustCompile(`^(\w+): jsonpath "([^"]+)"( nth 0)?$`)
	selected = regexp.MustCompile(`^\$\.(rows|fields)\[\?\(@\.(table|key) == '([a-z_]+)'\)\]\.(id|directory_id)$`)
)

// Replay the checked-in requests against the real handlers. The fixture uses
// only JSON bodies, exact response statuses and single-valued JSONPath captures.
func (c *sampleClient) apply(t *testing.T, filename string, vars map[string]string) int {
	t.Helper()
	raw, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, section := range strings.Split("\n"+strings.TrimSpace(string(raw)), "\n# ")[1:] {
		lines := strings.Split(section, "\n")
		method, address, ok := strings.Cut(lines[1], " ")
		path, local := strings.CutPrefix(address, "{{base_url}}/api")
		if !ok || !local {
			t.Fatalf("%s: invalid local request", lines[0])
		}
		var body []string
		var captures []string
		status := 0
		for _, line := range lines[2:] {
			switch {
			case strings.HasPrefix(line, "HTTP "):
				status, err = strconv.Atoi(strings.TrimPrefix(line, "HTTP "))
				if err != nil {
					t.Fatal(err)
				}
			case line == "" || line == "[Captures]" || line == "Content-Type: application/json" || line == "Cookie: {{session_cookie}}" || line == "X-XHSKY-CSRF: {{csrf}}":
			case status == 0:
				body = append(body, line)
			default:
				captures = append(captures, line)
			}
		}
		expand := func(text string) string {
			return variable.ReplaceAllStringFunc(text, func(token string) string {
				key := token[2 : len(token)-2]
				v, ok := vars[key]
				if !ok {
					t.Fatalf("%s: unresolved %s", lines[0], key)
				}
				return v
			})
		}
		response := c.request(t, method, expand(path), expand(strings.Join(body, "\n")), status)
		for _, line := range captures {
			m := capture.FindStringSubmatch(line)
			if m == nil {
				t.Fatalf("%s: invalid capture %s", filename, line)
			}
			var value any
			switch q := selected.FindStringSubmatch(m[2]); {
			case q != nil:
				for _, row := range response[q[1]].([]any) {
					item := row.(map[string]any)
					if item[q[2]] == q[3] {
						if value != nil {
							t.Fatalf("%s: ambiguous %s", path, m[2])
						}
						value = item[q[4]]
					}
				}
			case m[2] == "$.rows[0].id":
				rows := response["rows"].([]any)
				if len(rows) == 1 {
					value = rows[0].(map[string]any)["id"]
				}
			default:
				value = response[strings.TrimPrefix(m[2], "$.")]
			}
			if value == nil {
				t.Fatalf("%s: missing %s", lines[0], m[2])
			}
			vars[m[1]] = fmt.Sprint(value)
		}
		n++
	}
	if n == 0 {
		t.Fatal("empty request file", filename)
	}
	return n
}

// installWorkspace installs crm-workspace.json (the current version) after
// configuration.hurl, binding the sample's administrator, sales and manager
// groups.
func (c *sampleClient) installWorkspace(t *testing.T, vars map[string]string, want bool) packagebundle.Archive {
	t.Helper()
	raw, err := os.ReadFile("crm-workspace.json")
	if err != nil {
		t.Fatal(err)
	}
	var archive packagebundle.Archive
	if err = json.Unmarshal(raw, &archive); err != nil {
		t.Fatal(err)
	}
	return c.installWorkspaceArchive(t, vars, want, archive)
}

// installWorkspaceArchive installs the given crm-workspace package version
// after configuration.hurl, binding the sample's administrator, sales and
// manager groups.
func (c *sampleClient) installWorkspaceArchive(t *testing.T, vars map[string]string, want bool, archive packagebundle.Archive) packagebundle.Archive {
	t.Helper()
	bindings := map[string]string{"role.admin": vars["admin_role"], "role.sales": vars["sales_role"], "role.manager": vars["manager_role"]}
	payload, err := json.Marshal(map[string]any{"archive": archive, "bindings": json.RawMessage(fmt.Sprintf(`{"role.admin":%s,"role.sales":%s,"role.manager":%s}`,
		bindings["role.admin"], bindings["role.sales"], bindings["role.manager"]))})
	if err != nil {
		t.Fatal(err)
	}
	if got := c.request(t, "POST", "/b/packages/install", string(payload), 200)["installed"]; got != want {
		t.Fatalf("workspace installed=%v, want %t", got, want)
	}
	return archive
}

func TestF3CRM(t *testing.T) {
	db := testutil.InstalledDB(t)
	ctx := context.Background()
	var name string
	if err := db.QueryRow(ctx, "select current_database()").Scan(&name); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(name, "samplescrm") {
		t.Skip("use scripts/go-test.sh to provision the CRM sample package database")
	}
	c := sampleClient{app: app.New(db)}
	body, err := json.Marshal(map[string]string{"username": "admin", "password": os.Getenv("XHSKY_ADMIN_PASSWORD")})
	if err != nil {
		t.Fatal(err)
	}
	user := c.request(t, "POST", "/login", string(body), 200)
	c.csrf = user["csrf"].(string)

	raw, err := os.ReadFile("crm-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var archive packagebundle.Archive
	if err = json.Unmarshal(raw, &archive); err != nil {
		t.Fatal(err)
	}
	manifest, err := archive.Open()
	if err != nil {
		t.Fatal(err)
	}
	var group, queue int64
	if err = db.QueryRow(ctx, `select id from xhsky_group where name='管理员' and isactive and sys_client_id=(select sys_client_id from xhsky_user where id=$1)`, user["id"]).Scan(&group); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, "select id from sys_processqueue where name='LOCAL_MESSAGES' and isactive='Y'").Scan(&queue); err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(map[string]any{"archive": archive, "bindings": map[string]int64{"role.admin": group}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []bool{true, false} {
		if got := c.request(t, "POST", "/b/packages/install", string(payload), 200)["installed"]; got != want {
			t.Fatalf("installed=%v, want %t", got, want)
		}
	}
	vars := map[string]string{"report_queue": fmt.Sprint(queue), "reviewer": fmt.Sprint(user["id"]), "admin_role": fmt.Sprint(group)}
	var category int64
	if err = db.QueryRow(ctx, "select local_id from xhsky_package_item where package_key=$1 and stable_key='category.analysis'", manifest.Key).Scan(&category); err != nil {
		t.Fatal(err)
	}
	vars["analysis_category_id"] = fmt.Sprint(category)
	n := c.apply(t, "configuration.hurl", vars)
	download := c.request(t, "GET", "/b/packages?key=crm&version=5&published=1&download=1", "", 200)
	if download["sha256"] != archive.SHA256 || download["content"] != archive.Content {
		t.Fatal("published download differs from distributed archive")
	}
	t.Logf("%d package items, %d configuration requests, SHA-256 %s", len(manifest.Items), n, archive.SHA256)
	workspace := c.installWorkspace(t, vars, true)
	c.installWorkspace(t, vars, false)
	download = c.request(t, "GET", "/b/packages?key=crm-workspace&version=5&published=1&download=1", "", 200)
	if download["sha256"] != workspace.SHA256 || download["content"] != workspace.Content {
		t.Fatal("published workspace download differs from distributed archive")
	}
	checkWorkspace(t, &c, db, 0)

	create := func(table string, values map[string]any) any {
		t.Helper()
		b, err := json.Marshal(values)
		if err != nil {
			t.Fatal(err)
		}
		return c.request(t, "POST", "/data/crm_"+table, string(b), 201)["id"]
	}
	team := create("team", map[string]any{"name": "虚构销售组", "code": "DEMO", "manager_id": user["id"]})
	create("pool_rule", map[string]any{"name": "演示公海规则", "team_id": team})
	account := create("account", map[string]any{"name": "虚构星舟演示客户", "team_id": team})
	opportunity := create("opportunity", map[string]any{"name": "虚构试用商机", "account_id": account, "team_id": team, "expected_on": "2030-02-01", "manual_amount": 0})
	var stage, probability string
	if err = db.QueryRow(ctx, "select s.code,o.probability::text from crm_opportunity o join crm_stage s on s.id=o.stage_id where o.id=$1", opportunity).Scan(&stage, &probability); err != nil || stage != "CONTACT" || probability != "10.00" {
		t.Fatalf("initial opportunity stage %s, probability %s: %v", stage, probability, err)
	}
	// The workspace package's transitions: the loss dialog fields and the quote remedy (H4).
	edges := map[string]map[string]any{}
	for _, choice := range c.request(t, "GET", fmt.Sprintf("/data/crm_opportunity/%v/transitions", opportunity), "", 200)["choices"].([]any) {
		edges[fmt.Sprint(choice.(map[string]any)["code"])] = choice.(map[string]any)
	}
	if inputs, _ := edges["lost"]["input_fields"].([]any); len(inputs) != 3 || fmt.Sprint(edges["advance"]["on_reject_action"]) == "<nil>" ||
		edges["advance"]["on_reject_action"].(map[string]any)["label"] != "新建报价" {
		t.Fatal("opportunity transitions", edges)
	}
	// Loss dialog fields persist; the quote stage gate comes from the sample's G2 rule and G4 fields.
	c.request(t, "PATCH", fmt.Sprintf("/data/crm_opportunity/%v", opportunity), `{"loss_reason":"COMPETITOR","competitor":"虚构竞品公司","loss_note":"价格差异"}`, 200)
	saved := c.request(t, "GET", fmt.Sprintf("/data/crm_opportunity/%v", opportunity), "", 200)
	if saved["competitor"] != "虚构竞品公司" || saved["loss_note"] != "价格差异" {
		t.Fatal("competitor or loss note was not saved", saved["competitor"], saved["loss_note"])
	}
	step := func(status int) map[string]any {
		path := fmt.Sprintf("/data/crm_opportunity/%v/transitions", opportunity)
		view := c.request(t, "GET", path, "", 200)
		for _, choice := range view["choices"].([]any) {
			item := choice.(map[string]any)
			if item["code"] == "advance" {
				body, err := json.Marshal(map[string]any{"target": item["target"], "source": view["source"], "version": view["version"], "code": "advance", "confirmed": true})
				if err != nil {
					t.Fatal(err)
				}
				return c.request(t, "POST", path, string(body), status)
			}
		}
		t.Fatalf("advance is not offered: %v", view)
		return nil
	}
	step(200)
	if rejected := step(422); !strings.Contains(fmt.Sprint(rejected["error"]), "该阶段要求至少有 1 张报价单") {
		t.Fatal("advance to the quote stage without a quote:", rejected)
	}
	create("quote", map[string]any{"account_id": account, "opportunity_id": opportunity, "valid_until": "2030-12-31T23:59:59Z"})
	step(200)
	t.Log("quote stage requires a quote; loss reason, competitor and loss note saved")
	lead := create("lead", map[string]any{"company_name": "虚构星舟演示客户", "contact_name": "样例来访者", "team_id": team})
	convertPath := "/b/actions/crm_lead/" + vars["convert"] + "/execute"
	conversion, err := json.Marshal(map[string]any{"ids": []any{lead}, "request_key": "f3-convert-sample", "parameters": map[string]string{"account": fmt.Sprint(account)}})
	if err != nil {
		t.Fatal(err)
	}
	c.request(t, "POST", convertPath, string(conversion), 200)
	c.request(t, "POST", convertPath, string(conversion), 200)
	var converted bool
	if err = db.QueryRow(ctx, "select l.lead_state='CONVERTED' and l.account_id=$2 and c.account_id=$2 and l.converted_at is not null from crm_lead l join crm_contact c on c.id=l.contact_id where l.id=$1", lead, account).Scan(&converted); err != nil || !converted {
		t.Fatal("lead conversion", converted, err)
	}
	t.Logf("initial stage %s at %s%%; lead conversion and replay passed", stage, probability)
	productCategory := create("product_category", map[string]any{"code": "DEMO", "name": "演示配件"})
	product := create("product", map[string]any{"code": "DEMO01", "name": "虚构演示配件", "unit": "EACH", "category_id": productCategory, "standard_price": 100})
	quote := create("quote", map[string]any{"account_id": account, "valid_until": "2030-12-31T23:59:59Z", "discount_pct": 10, "tax_pct": 6})
	vars["draft_quote_id"] = fmt.Sprint(quote)
	vars["example_product_id"] = fmt.Sprint(product)
	vars["unused_line_no"] = "10"
	c.apply(t, "example.hurl", vars)
	var total string
	if err = db.QueryRow(ctx, "select total_amount::text from crm_quote where id=$1", quote).Scan(&total); err != nil || total != "0.00" {
		t.Fatal("example removal did not restore quote total", total, err)
	}
	b := create("quote_line", map[string]any{"quote_id": quote, "line_no": 10, "product_id": product, "quantity": 2})
	var price, line string
	if err = db.QueryRow(ctx, "select unit_price::text,line_amount::text from crm_quote_line where id=$1", b).Scan(&price, &line); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, "select total_amount::text from crm_quote where id=$1", quote).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if price != "100.00" || line != "200.00" || total != "190.80" {
		t.Fatal(price, line, total)
	}
	t.Logf("quote line %s × 2 = %s, discounted and taxed total %s; removable example passed", price, line, total)
	c.request(t, "PATCH", fmt.Sprintf("/data/crm_product/%v", product), `{"product_state":"OFF"}`, 200)
	historical := c.request(t, "GET", fmt.Sprintf("/data/crm_quote_line/%v", b), "", 200)
	if fmt.Sprint(historical["product_id"]) != fmt.Sprint(product) {
		t.Fatal("historical line lost its product", historical["product_id"])
	}
	c.request(t, "POST", "/data/crm_quote_line", fmt.Sprintf(`{"quote_id":%v,"line_no":11,"product_id":%v,"quantity":1}`, quote, product), 422)
	t.Log("off-sale product rejected on new line; historical line retained its product")

}
