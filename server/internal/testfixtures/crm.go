// CRM fixture requests are dispatched in process to the normal API. Installation
// is intended for freshly cloned disposable databases, just like the E2E setup.
package testfixtures

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"xh-sky/server/internal/published"
)

//go:embed crm_interactions.sql
var crmInteractions string

func installCRMInteractions(ctx context.Context, tx pgx.Tx) error {
	tag, err := tx.Exec(ctx, "insert into q4_fixture_install(name) values('crm-interactions-v1') on conflict do nothing")
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 0 {
		if _, err = tx.Exec(ctx, crmInteractions); err != nil {
			return err
		}
		if _, err = published.Publish(ctx, tx, nil, "CRM test interactions"); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

type crmClient struct {
	handler http.Handler
	cookie  *http.Cookie
	csrf    string
}

func (c *crmClient) request(ctx context.Context, method, path, body string, want int) (map[string]any, error) {
	req := httptest.NewRequestWithContext(ctx, method, "/api"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if c.cookie != nil {
		req.AddCookie(c.cookie)
		req.Header.Set("X-XHSKY-CSRF", c.csrf)
	}
	rec := httptest.NewRecorder()
	c.handler.ServeHTTP(rec, req)
	if rec.Code != want {
		return nil, fmt.Errorf("CRM fixture %s %s: HTTP %d, want %d", method, path, rec.Code, want)
	}
	var out map[string]any
	dec := json.NewDecoder(rec.Body)
	dec.UseNumber()
	if err := dec.Decode(&out); err != nil {
		return nil, err
	}
	if path == "/login" {
		cookies := rec.Result().Cookies()
		token, ok := out["csrf"].(string)
		if len(cookies) == 0 || !ok || token == "" {
			return nil, fmt.Errorf("CRM fixture login missing session")
		}
		c.cookie, c.csrf = cookies[0], token
	}
	return out, nil
}

var capturePath = regexp.MustCompile(`^\$\.(fields|rows)\[\?\(@\.(key|table) == '([a-z_]+)'\)\]\.(id|directory_id)$`)
var captureLine = regexp.MustCompile(`^(\w+): jsonpath "([^"]+)"( nth 0)?$`)

func crmCapture(result map[string]any, path string) (any, error) {
	if path == "$.rows[0].id" {
		rows, _ := result["rows"].([]any)
		if len(rows) == 1 {
			row, _ := rows[0].(map[string]any)
			if id := row["id"]; id != nil {
				return id, nil
			}
		}
	} else if m := capturePath.FindStringSubmatch(path); m != nil {
		rows, _ := result[m[1]].([]any)
		var found any
		for _, v := range rows {
			row, _ := v.(map[string]any)
			if row[m[2]] == m[3] {
				if found != nil {
					return nil, fmt.Errorf("ambiguous capture %s", path)
				}
				found = row[m[4]]
			}
		}
		if found != nil {
			return found, nil
		}
	} else if v := result[strings.TrimPrefix(path, "$.")]; v != nil {
		return v, nil
	}
	return nil, fmt.Errorf("missing capture %s", path)
}

// Replay the local request, JSON body, response status and capture subset used
// by the distributed configuration. Unknown syntax must fail the fixture setup.
func (c *crmClient) configure(ctx context.Context, raw string, vars map[string]string) error {
	sections := strings.Split("\n"+strings.TrimSpace(raw), "\n# ")[1:]
	if len(sections) == 0 {
		return fmt.Errorf("empty CRM configuration")
	}
	for _, section := range sections {
		lines := strings.Split(section, "\n")
		if len(lines) < 3 {
			return fmt.Errorf("incomplete CRM request")
		}
		method, address, _ := strings.Cut(lines[1], " ")
		path, ok := strings.CutPrefix(address, "{{base_url}}/api/")
		if !ok {
			return fmt.Errorf("expected a local API path in %s", lines[0])
		}
		var body, captures []string
		status := 0
		for _, line := range lines[2:] {
			switch {
			case strings.HasPrefix(line, "HTTP "):
				var err error
				status, err = strconv.Atoi(strings.TrimPrefix(line, "HTTP "))
				if err != nil {
					return err
				}
			case line == "" || line == "[Captures]" || line == "Content-Type: application/json" || line == "Cookie: {{session_cookie}}" || line == "X-XHSKY-CSRF: {{csrf}}":
			case status == 0:
				body = append(body, line)
			default:
				captures = append(captures, line)
			}
		}
		data := strings.Join(body, "\n")
		for k, v := range vars {
			key := "{{" + k + "}}"
			path = strings.ReplaceAll(path, key, v)
			data = strings.ReplaceAll(data, key, v)
		}
		if status == 0 || strings.Contains(path, "{{") || strings.Contains(data, "{{") {
			return fmt.Errorf("incomplete request %s", lines[0])
		}
		out, err := c.request(ctx, method, "/"+path, data, status)
		if err != nil {
			return fmt.Errorf("%s: %w", lines[0], err)
		}
		for _, line := range captures {
			m := captureLine.FindStringSubmatch(line)
			if m == nil {
				return fmt.Errorf("invalid capture in %s", lines[0])
			}
			v, err := crmCapture(out, m[2])
			if err != nil {
				return fmt.Errorf("%s: %w", lines[0], err)
			}
			vars[m[1]] = fmt.Sprint(v)
		}
	}
	return nil
}

func InstallCRM(ctx context.Context, db *pgxpool.Pool, handler http.Handler) error {
	if err := CheckDatabase(ctx, db); err != nil {
		return err
	}
	// Hold a fixture-only lock while the independent API requests commit. A
	// completion receipt distinguishes re-entry from an interrupted installation.
	guard, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer guard.Rollback(ctx)
	if _, err = guard.Exec(ctx, "select pg_advisory_xact_lock(974000,1)"); err != nil {
		return err
	}
	if _, err = guard.Exec(ctx, "create table if not exists q4_fixture_install (name text primary key)"); err != nil {
		return err
	}
	var ready bool
	if err = guard.QueryRow(ctx, "select exists(select from q4_fixture_install where name='crm-v1')").Scan(&ready); err != nil {
		return err
	}
	if ready {
		return installCRMInteractions(ctx, guard)
	}
	archive, err := os.ReadFile("samples/crm/crm-v1.json")
	if err != nil {
		return err
	}
	config, err := os.ReadFile("samples/crm/configuration.hurl")
	if err != nil {
		return err
	}
	c := crmClient{handler: handler}
	login, err := json.Marshal(map[string]string{"username": "admin", "password": os.Getenv("XHSKY_ADMIN_PASSWORD")})
	if err != nil {
		return err
	}
	user, err := c.request(ctx, "POST", "/login", string(login), 200)
	if err != nil {
		return err
	}
	var group, queue, category int64
	if err = db.QueryRow(ctx, `select id from xhsky_group where name='管理员' and isactive and sys_client_id=(select sys_client_id from xhsky_user where id=$1)`, fmt.Sprint(user["id"])).Scan(&group); err != nil {
		return err
	}
	if err = db.QueryRow(ctx, `select id from sys_processqueue where name='LOCAL_MESSAGES' and isactive='Y'`).Scan(&queue); err != nil {
		return err
	}
	payload, err := json.Marshal(map[string]any{"archive": json.RawMessage(archive), "bindings": map[string]int64{"role.admin": group}})
	if err != nil {
		return err
	}
	result, err := c.request(ctx, "POST", "/b/packages/install", string(payload), 200)
	if err != nil {
		return err
	}
	if result["installed"] != true {
		return fmt.Errorf("CRM fixtures require a freshly installed test database")
	}
	if err = db.QueryRow(ctx, `select local_id from xhsky_package_item where package_key='crm' and stable_key='category.analysis'`).Scan(&category); err != nil {
		return err
	}
	vars := map[string]string{"report_queue": fmt.Sprint(queue), "reviewer": fmt.Sprint(user["id"]), "admin_role": fmt.Sprint(group), "analysis_category_id": fmt.Sprint(category)}
	if err := c.configure(ctx, string(config), vars); err != nil {
		return err
	}
	// The workspace package refers to the portal, reports and actions configured above.
	workspace, err := os.ReadFile("samples/crm/crm-workspace.json")
	if err != nil {
		return err
	}
	roles := map[string]any{"role.admin": group}
	for role, name := range map[string]string{"role.sales": "sales_role", "role.manager": "manager_role"} {
		if roles[role], err = strconv.ParseInt(vars[name], 10, 64); err != nil {
			return fmt.Errorf("CRM workspace binding %s: %w", role, err)
		}
	}
	payload, err = json.Marshal(map[string]any{"archive": json.RawMessage(workspace), "bindings": roles})
	if err != nil {
		return err
	}
	if result, err = c.request(ctx, "POST", "/b/packages/install", string(payload), 200); err != nil {
		return err
	}
	if result["installed"] != true {
		return fmt.Errorf("CRM workspace package was not installed")
	}

	// Keep business data separate from the distributed package. All references
	// use IDs returned by the preceding request in this database.
	ids := map[string]any{"admin": user["id"]}
	for _, row := range []struct {
		table, key string
		values     map[string]any
		refs       map[string]string
	}{
		{"crm_team", "team", map[string]any{"code": "FIXTURE", "name": "测试销售团队"}, map[string]string{"manager_id": "admin"}},
		{"crm_pool_rule", "rule", map[string]any{"name": "测试公海规则"}, map[string]string{"team_id": "team"}},
		{"crm_account", "account", map[string]any{"name": "夹具客户甲"}, map[string]string{"team_id": "team"}},
		{"crm_account", "other", map[string]any{"name": "夹具客户乙"}, map[string]string{"team_id": "team"}},
		{"crm_contact", "contact", map[string]any{"name": "夹具联系人甲"}, map[string]string{"account_id": "account"}},
		{"crm_contact", "empty", map[string]any{"name": "夹具联系人乙"}, map[string]string{"account_id": "other"}},
		{"crm_contact_pref", "pref", map[string]any{"channel": "EMAIL", "notes": "偏好邮件"}, map[string]string{"contact_id": "contact"}},
		{"crm_opportunity", "opportunity", map[string]any{"name": "测试商机", "manual_amount": 100, "expected_on": "2030-02-01"}, map[string]string{"account_id": "account", "team_id": "team"}},
		{"crm_product_category", "category", map[string]any{"code": "FIXTURE", "name": "测试配件"}, nil},
		{"crm_product", "product", map[string]any{"code": "FIXTURE-P", "name": "测试产品", "unit": "EACH", "standard_price": 100}, map[string]string{"category_id": "category"}},
		{"crm_quote", "quote", map[string]any{"valid_until": "2035-12-31T23:59:59Z", "discount_pct": 10, "tax_pct": 6}, map[string]string{"account_id": "account", "contact_id": "contact"}},
		{"crm_quote_line", "line", map[string]any{"line_no": 10, "quantity": 2}, map[string]string{"quote_id": "quote", "product_id": "product"}},
	} {
		for field, key := range row.refs {
			row.values[field] = ids[key]
		}
		body, err := json.Marshal(row.values)
		if err != nil {
			return err
		}
		record, err := c.request(ctx, "POST", "/data/"+row.table, string(body), 201)
		if err != nil {
			return err
		}
		if record["id"] == nil {
			return fmt.Errorf("missing %s fixture ID", row.table)
		}
		ids[row.key] = record["id"]
	}
	if _, err = guard.Exec(ctx, "insert into q4_fixture_install(name) values('crm-v1')"); err != nil {
		return err
	}
	return installCRMInteractions(ctx, guard)
}
