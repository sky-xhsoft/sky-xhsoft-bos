package crm_test

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"xh-sky/server/internal/app"
	"xh-sky/server/internal/packagebundle"
	"xh-sky/server/internal/testutil"
)

// F6-DEMO: load demo-data.json through the product API on a database where the
// CRM example package is installed, then check references, amounts and reports.
// The file name sorts after sample_test.go so that, in a full package run, the
// package is already installed and configured by TestF3CRM; run alone, this
// test installs it itself.

var demoDiag = flag.Bool("demodiag", false, "diagnose: drop fields the API reports as not writable and keep going")

type demoRecord struct {
	Ref    string         `json:"ref"`
	Values map[string]any `json:"values"`
	Where  map[string]any `json:"where"`
	Expect map[string]any `json:"expect"`
	Result map[string]any `json:"result"`
}

type demoEntry struct {
	Table   string       `json:"table"`
	Op      string       `json:"op"`
	Action  string       `json:"action"`
	Records []demoRecord `json:"records"`
}

type demoFile struct {
	Format string      `json:"format"`
	Tables []demoEntry `json:"tables"`
}

// numberField is the server-assigned business number of each numbered table.
var numberField = map[string]string{
	"crm_account": "account_no", "crm_lead": "lead_no", "crm_quote": "quote_no", "crm_contract": "contract_no",
	"crm_payment": "payment_no", "crm_invoice": "request_no", "crm_service_case": "case_no",
}

// demoAPI is a client that reports failures instead of aborting.
type demoAPI struct {
	app    *app.App
	cookie *http.Cookie
	csrf   string
}

func (c *demoAPI) call(method, path string, body any) (int, map[string]any) {
	return c.callWith(method, path, body, nil)
}

func (c *demoAPI) callWith(method, path string, body any, header map[string]string) (int, map[string]any) {
	var raw []byte
	if body != nil {
		raw, _ = json.Marshal(body)
	}
	r := httptest.NewRequest(method, "/api"+path, strings.NewReader(string(raw)))
	r.Header.Set("Content-Type", "application/json")
	for k, v := range header {
		r.Header.Set(k, v)
	}
	if c.cookie != nil {
		r.AddCookie(c.cookie)
		r.Header.Set("X-XHSKY-CSRF", c.csrf)
	}
	w := httptest.NewRecorder()
	c.app.ServeHTTP(w, r)
	if path == "/login" {
		c.cookie = w.Result().Cookies()[0]
	}
	var out map[string]any
	dec := json.NewDecoder(w.Body)
	dec.UseNumber()
	_ = dec.Decode(&out)
	return w.Code, out
}

func rat(v any) (*big.Rat, bool) {
	r, ok := new(big.Rat).SetString(strings.TrimSpace(fmt.Sprint(v)))
	return r, ok
}

func TestF6DemoData(t *testing.T) {
	db := testutil.InstalledDB(t)
	ctx := context.Background()
	var dbname string
	if err := db.QueryRow(ctx, "select current_database()").Scan(&dbname); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(dbname, "samplescrm") {
		t.Skip("use scripts/go-test.sh to provision the CRM sample package database")
	}
	api := &demoAPI{app: app.New(db)}
	sc := sampleClient{app: api.app}
	login, _ := json.Marshal(map[string]string{"username": "admin", "password": os.Getenv("XHSKY_ADMIN_PASSWORD")})
	user := sc.request(t, "POST", "/login", string(login), 200)
	sc.csrf = user["csrf"].(string)
	api.cookie, api.csrf = sc.cookie, sc.csrf

	var installed bool
	if err := db.QueryRow(ctx, "select to_regclass('public.crm_account') is not null").Scan(&installed); err != nil {
		t.Fatal(err)
	}
	if !installed {
		installCRM(t, &sc, db, user)
	}

	raw, err := os.ReadFile("demo-data.json")
	if err != nil {
		t.Fatal(err)
	}
	var file demoFile
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if err = dec.Decode(&file); err != nil || file.Format != "crm-demo-data-v1" {
		t.Fatal("demo-data.json", file.Format, err)
	}

	ids := map[string]string{}     // ref -> row id
	tableOf := map[string]string{} // ref -> table
	created := map[string]int{}
	patched := map[string]int{}
	var failures []string
	cascade := 0
	fail := func(table, ref, what string, status int, body map[string]any) {
		msg := fmt.Sprintf("%s %s: %s (HTTP %d %v)", table, ref, what, status, body["error"])
		failures = append(failures, msg)
		if status == 0 && body == nil {
			cascade++ // consequence of an earlier failure; counted, not listed
			return
		}
		t.Log("FAIL " + msg)
	}
	actionIDs := map[string]string{}
	actionID := func(table, name string) (string, bool) {
		key := table + "/" + name
		if id, ok := actionIDs[key]; ok {
			return id, true
		}
		var id int64
		if err := db.QueryRow(ctx, `select a.id from sys_action a join sys_table t on t.id=a.sys_table_id
 where a.name=$1 and lower(t.name)=$2 and a.isactive='Y'`, name, table).Scan(&id); err != nil {
			return "", false
		}
		actionIDs[key] = fmt.Sprint(id)
		return actionIDs[key], true
	}
	diagnose := *demoDiag // list every unwritable field instead of stopping at the first
	diagSeen := map[string]bool{}
	unwritable := regexp.MustCompile(`字段不可写：(\w+)`)
	resolve := func(table, ref string, values map[string]any) (map[string]any, bool) {
		out := map[string]any{}
		ok := true
		for k, v := range values {
			if s, isString := v.(string); isString && strings.HasPrefix(s, "@") {
				id, found := ids[s[1:]]
				if !found {
					fail(table, ref, "unresolved reference "+s, 0, nil)
					ok = false
					continue
				}
				out[k] = json.Number(id)
				continue
			}
			if v == nil && k != "assignee_id" {
				continue
			}
			out[k] = v
		}
		return out, ok
	}

	for _, entry := range file.Tables {
		for _, r := range entry.Records {
			switch entry.Op {
			case "existing":
				var id int64
				query, value := "select id from "+entry.Table+" where code=$1 and isactive='Y'", fmt.Sprint(r.Where["code"])
				if entry.Table == "sys_users" {
					query, value = "select id from xhsky_user where username=$1 and isactive", fmt.Sprint(r.Where["name"])
				}
				if err := db.QueryRow(ctx, query, value).Scan(&id); err != nil {
					fail(entry.Table, r.Ref, "existing row not found: "+err.Error(), 0, map[string]any{"error": err.Error()})
					continue
				}
				ids[r.Ref], tableOf[r.Ref] = fmt.Sprint(id), entry.Table
			case "create":
				body, ok := resolve(entry.Table, r.Ref, r.Values)
				if !ok {
					continue
				}
				status, out := api.call("POST", "/data/"+entry.Table, body)
				for diagnose && status == 422 {
					m := unwritable.FindStringSubmatch(fmt.Sprint(out["error"]))
					if m == nil {
						break
					}
					if key := "create/" + entry.Table + "." + m[1]; !diagSeen[key] {
						diagSeen[key] = true
						t.Logf("DIAG %s: field %s is not writable on create (first seen at %s)", entry.Table, m[1], r.Ref)
					}
					delete(body, m[1])
					status, out = api.call("POST", "/data/"+entry.Table, body)
				}
				if status != 201 {
					fail(entry.Table, r.Ref, "create", status, out)
					continue
				}
				ids[r.Ref], tableOf[r.Ref] = fmt.Sprint(out["id"]), entry.Table
				created[entry.Table]++
			case "patch":
				id, found := ids[r.Ref]
				if !found {
					fail(entry.Table, r.Ref, "patch of a record that was not created", 0, nil)
					continue
				}
				body, ok := resolve(entry.Table, r.Ref, r.Values)
				if !ok {
					continue
				}
				status, out := api.call("PATCH", "/data/"+entry.Table+"/"+id, body)
				for diagnose && status == 422 {
					m := unwritable.FindStringSubmatch(fmt.Sprint(out["error"]))
					if m == nil {
						break
					}
					if key := "update/" + entry.Table + "." + m[1]; !diagSeen[key] {
						diagSeen[key] = true
						t.Logf("DIAG %s: field %s is not writable on update (first seen at %s)", entry.Table, m[1], r.Ref)
					}
					delete(body, m[1])
					status, out = api.call("PATCH", "/data/"+entry.Table+"/"+id, body)
				}
				if status != 200 {
					fail(entry.Table, r.Ref, fmt.Sprintf("patch %v", r.Values), status, out)
					continue
				}
				patched[entry.Table]++
			case "membership":
				id, found := ids[r.Ref]
				var group int64
				if !found {
					fail(entry.Table, r.Ref, "membership of a user that was not created", 0, nil)
					continue
				}
				if err := db.QueryRow(ctx, "select id from xhsky_group where name=$1 and isactive", fmt.Sprint(r.Values["group"])).Scan(&group); err != nil {
					fail(entry.Table, r.Ref, "group not found: "+err.Error(), 0, map[string]any{"error": err.Error()})
					continue
				}
				var userID int64
				fmt.Sscan(id, &userID)
				status, out := api.call("PUT", "/b/memberships", map[string]any{"user_id": userID, "group_id": group, "add": true})
				if status != 200 {
					fail(entry.Table, r.Ref, fmt.Sprint("join group ", r.Values["group"]), status, out)
					continue
				}
				patched[entry.Table]++
			case "submit":
				id, found := ids[r.Ref]
				if !found {
					fail(entry.Table, r.Ref, "submit of a record that was not created", 0, nil)
					continue
				}
				// A workflow-bound table needs the document's current version in a header.
				// (the version column is hidden from the record API, so it is read directly)
				var version string
				if err := db.QueryRow(ctx, "select version::text from "+entry.Table+" where id=$1", id).Scan(&version); err != nil {
					fail(entry.Table, r.Ref, "read version before submit: "+err.Error(), 0, map[string]any{"error": err.Error()})
					continue
				}
				status, out := api.callWith("POST", "/data/"+entry.Table+"/"+id+"/submit", map[string]any{},
					map[string]string{"X-XHSKY-Workflow-Version": version})
				if status != 200 {
					fail(entry.Table, r.Ref, "submit", status, out)
					continue
				}
				patched[entry.Table]++
			case "transition":
				id, found := ids[r.Ref]
				if !found {
					fail(entry.Table, r.Ref, "transition of a record that was not created", 0, nil)
					continue
				}
				code := fmt.Sprint(r.Values["code"])
				path := "/data/" + entry.Table + "/" + id + "/transitions"
				status, view := api.call("GET", path, nil)
				var target string
				if status == 200 {
					choices, _ := view["choices"].([]any)
					for _, c := range choices {
						if m, ok := c.(map[string]any); ok && fmt.Sprint(m["code"]) == code {
							target = fmt.Sprint(m["target"])
						}
					}
				}
				if target == "" {
					fail(entry.Table, r.Ref, fmt.Sprintf("transition %q is not offered from state %v (choices %v)", code, view["source"], view["choices"]), status, map[string]any{"error": view["error"]})
					continue
				}
				status, out := api.call("POST", path, map[string]any{"target": target, "source": view["source"], "version": view["version"], "code": code, "confirmed": true})
				if status != 200 {
					fail(entry.Table, r.Ref, "transition "+code, status, out)
					continue
				}
				patched[entry.Table]++
			case "action":
				id, found := ids[r.Ref]
				aid, haveAction := actionID(entry.Table, entry.Action)
				if !found || !haveAction {
					fail(entry.Table, r.Ref, fmt.Sprintf("action %s: record or action missing", entry.Action), 0, map[string]any{"error": "missing"})
					continue
				}
				body, ok := resolve(entry.Table, r.Ref, r.Values)
				if !ok {
					continue
				}
				params := map[string]string{}
				for k, v := range body {
					params[k] = fmt.Sprint(v)
				}
				status, out := api.call("POST", fmt.Sprintf("/b/actions/%s/%s/execute", entry.Table, aid), map[string]any{
					"ids": []json.Number{json.Number(id)}, "request_key": "f6demo-" + entry.Action + "-" + r.Ref, "confirmed": true, "parameters": params})
				if status != 200 {
					fail(entry.Table, r.Ref, "action "+entry.Action, status, out)
					continue
				}
				patched[entry.Table]++
				if r.Result != nil {
					// the action created a record: pick its id up from the acted-on row
					status, row := api.call("GET", "/data/"+entry.Table+"/"+id, nil)
					made := fmt.Sprint(row[fmt.Sprint(r.Result["column"])])
					if status != 200 || made == "" || made == "<nil>" {
						fail(entry.Table, r.Ref, "action "+entry.Action+" did not report its result", status, row)
						continue
					}
					ref, tbl := fmt.Sprint(r.Result["ref"]), fmt.Sprint(r.Result["table"])
					ids[ref], tableOf[ref] = made, tbl
					created[tbl]++
				}
			default:
				t.Fatal("unknown op", entry.Op)
			}
		}
	}

	// Read every created record back: relations must equal the mapped ids, the
	// server-computed amounts must equal the expected ones.
	numbers := map[string]string{}
	var mismatches []string
	checked := 0
	type target struct {
		table, ref string
		rec        demoRecord
		relations  bool // compare "@ref" values (not for action parameters)
	}
	var targets []target
	for _, entry := range file.Tables {
		for _, r := range entry.Records {
			switch {
			case entry.Op == "create":
				targets = append(targets, target{entry.Table, r.Ref, r, true})
			case entry.Op == "action" && r.Result != nil:
				targets = append(targets, target{fmt.Sprint(r.Result["table"]), fmt.Sprint(r.Result["ref"]), r, false})
			}
		}
	}
	for _, tg := range targets {
		id, found := ids[tg.ref]
		if !found {
			continue
		}
		status, row := api.call("GET", "/data/"+tg.table+"/"+id, nil)
		if status != 200 {
			mismatches = append(mismatches, fmt.Sprintf("%s %s: read back HTTP %d", tg.table, tg.ref, status))
			continue
		}
		checked++
		if f := numberField[tg.table]; f != "" {
			numbers[tg.ref] = fmt.Sprint(row[f])
		}
		wantRef := func(k string, v any) {
			if s, isString := v.(string); isString && strings.HasPrefix(s, "@") && fmt.Sprint(row[k]) != ids[s[1:]] {
				mismatches = append(mismatches, fmt.Sprintf("%s %s.%s = %v, want %s (%s)", tg.table, tg.ref, k, row[k], ids[s[1:]], s))
			}
		}
		if tg.relations {
			for k, v := range tg.rec.Values {
				wantRef(k, v)
			}
		}
		for k, want := range tg.rec.Expect {
			if s, isString := want.(string); isString && strings.HasPrefix(s, "@") {
				wantRef(k, want)
				continue
			}
			got, w1 := rat(row[k])
			exp, w2 := rat(want)
			if w1 && w2 {
				if got.Cmp(exp) != 0 {
					mismatches = append(mismatches, fmt.Sprintf("%s %s.%s = %v, want %v", tg.table, tg.ref, k, row[k], want))
				}
			} else if fmt.Sprint(row[k]) != fmt.Sprint(want) {
				mismatches = append(mismatches, fmt.Sprintf("%s %s.%s = %v, want %v", tg.table, tg.ref, k, row[k], want))
			}
		}
	}

	// Server-generated business numbers.
	pattern := map[string]*regexp.Regexp{
		"crm_account": regexp.MustCompile(`^CUS-\d{6}-\d{5}$`), "crm_lead": regexp.MustCompile(`^LEAD-\d{8}-\d{5}$`),
		"crm_quote": regexp.MustCompile(`^QUO-\d{8}-\d{5}$`), "crm_contract": regexp.MustCompile(`^CON-\d{8}-\d{5}$`),
		"crm_payment": regexp.MustCompile(`^PAY-\d{8}-\d{5}$`), "crm_invoice": regexp.MustCompile(`^INV-\d{8}-\d{5}$`),
		"crm_service_case": regexp.MustCompile(`^CASE-\d{8}-\d{5}$`),
	}
	seen := map[string]string{}
	for ref, n := range numbers {
		if !pattern[tableOf[ref]].MatchString(n) {
			mismatches = append(mismatches, fmt.Sprintf("%s: server number %q has an unexpected format", ref, n))
		}
		if other, dup := seen[n]; dup {
			mismatches = append(mismatches, fmt.Sprintf("%s and %s share number %s", ref, other, n))
		}
		seen[n] = ref
	}

	// Aggregates computed by the configured rules, compared with the loaded rows.
	one := func(sql string, args ...any) string {
		var v string
		if err := db.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			t.Fatalf("%v: %s", err, sql)
		}
		return v
	}
	idList := func(prefix string) []int64 {
		var out []int64
		for ref, id := range ids {
			if strings.HasPrefix(ref, prefix) {
				var n int64
				fmt.Sscan(id, &n)
				out = append(out, n)
			}
		}
		return out
	}
	check := func(name, got, want string) {
		if got != want {
			mismatches = append(mismatches, fmt.Sprintf("%s: got %s, want %s", name, got, want))
		}
	}
	opps, cons := idList("OPP-"), idList("CON-")
	check("opportunities by stage",
		one(`select coalesce(string_agg(s.code||'='||n,' ' order by s.sort_no),'') from
 (select stage_id,count(*) n from crm_opportunity where id=any($1) group by 1) o join crm_stage s on s.id=o.stage_id`, opps),
		"CONTACT=8 NEEDS=8 OFFER=8 NEGOTIATE=6 WON=7 LOST=5")
	check("lost opportunities without reason or closing date",
		one(`select count(*) from crm_opportunity o join crm_stage s on s.id=o.stage_id where o.id=any($1) and s.terminal_flag='Y'
 and (o.closed_on is null or (s.won_flag='N' and coalesce(o.loss_reason,'')=''))`, opps), "0")
	check("opportunity expected amount",
		one(`select count(*) from crm_opportunity o where id=any($1) and o.expected_amount is distinct from
 coalesce(o.manual_amount, (select sum(q.total_amount) from crm_quote q where q.opportunity_id=o.id and q.isactive='Y'
 and q.superseded_flag='N' and q.quote_state in ('APPROVED','SENT','ACCEPTED')), 0)`, opps), "0")
	check("contract paid/unpaid amounts",
		one(`select count(*) from crm_contract c where id=any($1) and (
 c.paid_amount is distinct from coalesce((select sum(p.amount) from crm_payment p where p.contract_id=c.id and p.isactive='Y'),0)
 or c.unpaid_amount is distinct from c.amount - c.paid_amount)`, cons), "0")
	check("quote-sourced contract amount equals quote total",
		one(`select count(*) from crm_contract c join crm_quote q on q.id=c.quote_id where c.id=any($1) and c.amount<>q.total_amount`, cons), "0")
	check("payment plan received",
		one(`select count(*) from crm_payment_plan pl where id=any($1) and pl.received_amount is distinct from
 coalesce((select sum(p.amount) from crm_payment p where p.plan_id=pl.id and p.isactive='Y'),0)`, idList("CON-")), "0")
	check("contracts paid in full are complete",
		one(`select count(*) from crm_contract where id=any($1) and paid_amount=amount and contract_state<>'COMPLETE'`, cons), "0")
	byState := func(table, column, prefix string) string {
		return one(`select coalesce(string_agg(s||'='||n,' ' order by s),'') from (select `+column+` s,count(*) n from `+table+
			` where id=any($1) group by 1) x`, idList(prefix))
	}
	check("lead states", byState("crm_lead", "lead_state", "LEAD-"), "CONVERTED=4 INVALID=4 NEW=16 WORKING=8")
	check("task states", byState("crm_task", "task_state", "TSK-"), "CANCELLED=4 DOING=6 DONE=6 TODO=12")
	check("service case states", byState("crm_service_case", "case_state", "CASE-"), "CLOSED=2 OPEN=2 RESOLVED=2 WORKING=2")
	check("invoice states", byState("crm_invoice", "invoice_state", "INV-"), "ISSUED=6 REQUESTED=2")
	check("accounts in the public pool", one(`select count(*) from crm_account where id=any($1) and assignee_id is null`, idList("CUS-")), "4")
	check("accounts marked lost", one(`select count(*) from crm_account where id=any($1) and account_state='LOST'`, idList("CUS-")), "2")
	check("accounts with contracts are WON, others are not",
		one(`select count(*) from crm_account a where id=any($1) and account_state<>'LOST' and
 exists(select 1 from crm_contract c where c.account_id=a.id and c.id=any($2)) <> (account_state='WON')`, idList("CUS-"), cons), "0")
	check("accounts assigned to the planned owners",
		one(`select count(*) from crm_account a where id=any($1) and assignee_id is not null and assignee_id not in
 (select id from xhsky_user where username like 'demosales%')`, idList("CUS-")), "0")
	check("every demo lead, task and activity has exactly one parent",
		one(`select (select count(*) from crm_task where id=any($1) and num_nonnulls(account_id,contact_id,opportunity_id,lead_id)<>1)
 +(select count(*) from crm_activity where id=any($2) and num_nonnulls(account_id,contact_id,opportunity_id,lead_id)<>1)`,
			idList("TSK-"), idList("ACT-")), "0")
	t.Logf("contracts by state: %s", one(`select coalesce(string_agg(contract_state||'='||n,' '),'') from (select contract_state,count(*) n from crm_contract where id=any($1) group by 1 order by 1) x`, cons))
	t.Logf("quotes by state: %s", one(`select coalesce(string_agg(quote_state||'='||n,' '),'') from (select quote_state,count(*) n from crm_quote where id=any($1) group by 1 order by 1) x`, idList("QUO-")))
	t.Logf("total contract amount %s, received %s, invoiced %s",
		one(`select coalesce(sum(amount),0)::text from crm_contract where id=any($1)`, cons),
		one(`select coalesce(sum(amount),0)::text from crm_payment where isactive='Y' and contract_id=any($1)`, cons),
		one(`select coalesce(sum(amount),0)::text from crm_invoice where isactive='Y' and invoice_state<>'VOID' and contract_id=any($1)`, cons))

	// Statistical reports must return data.
	var reportLines []string
	for _, name := range []string{"销售漏斗", "成交分析", "回款统计", "客户分布", "市场活动成效"} {
		var rid int64
		if err := db.QueryRow(ctx, "select id from re_v_cxtab where name=$1 and isactive='Y'", name).Scan(&rid); err != nil {
			mismatches = append(mismatches, fmt.Sprintf("report %s: %v", name, err))
			continue
		}
		path := fmt.Sprintf("/e/config/templates/%d", rid)
		status, def := api.call("GET", path+"/definition?published=1", nil)
		if status != 200 {
			mismatches = append(mismatches, fmt.Sprintf("report %s definition: HTTP %d %v", name, status, def["error"]))
			continue
		}
		status, res := api.call("POST", path+"/run", map[string]any{"revision": def["revision"]})
		rows, _ := res["rows"].([]any)
		if status != 200 || len(rows) == 0 {
			mismatches = append(mismatches, fmt.Sprintf("report %s run: HTTP %d, %d rows, %v", name, status, len(rows), res["error"]))
			continue
		}
		reportLines = append(reportLines, fmt.Sprintf("%s: %d rows from %v source rows", name, len(rows), res["source_rows"]))
	}
	for _, l := range reportLines {
		t.Log("report " + l)
	}

	// Summary by table.
	var tables []string
	for tbl := range created {
		tables = append(tables, tbl)
	}
	sort.Strings(tables)
	total := 0
	for _, tbl := range tables {
		total += created[tbl]
		t.Logf("table %-22s created %3d  state/field patches %3d", tbl, created[tbl], patched[tbl])
	}
	t.Logf("%d records created, %d read back and compared, %d failures (%d follow-on), %d mismatches", total, checked, len(failures), cascade, len(mismatches))
	for _, m := range mismatches {
		t.Log("MISMATCH " + m)
	}
	if len(failures)+len(mismatches) > 0 {
		t.Fatalf("%d write failures, %d mismatches", len(failures), len(mismatches))
	}
}

// installCRM mirrors the first half of TestF3CRM: install the package, bind the
// administrator group, then replay configuration.hurl.
func installCRM(t *testing.T, c *sampleClient, db *pgxpool.Pool, user map[string]any) {
	t.Helper()
	ctx := context.Background()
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
	var group, queue, category int64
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
	if got := c.request(t, "POST", "/b/packages/install", string(payload), 200)["installed"]; got != true {
		t.Fatalf("installed=%v, want true", got)
	}
	if err = db.QueryRow(ctx, "select local_id from xhsky_package_item where package_key=$1 and stable_key='category.analysis'", manifest.Key).Scan(&category); err != nil {
		t.Fatal(err)
	}
	vars := map[string]string{"report_queue": fmt.Sprint(queue), "reviewer": fmt.Sprint(user["id"]),
		"admin_role": fmt.Sprint(group), "analysis_category_id": fmt.Sprint(category)}
	t.Logf("installed CRM package: %d items, %d configuration requests", len(manifest.Items), c.apply(t, "configuration.hurl", vars))
	c.installWorkspace(t, vars, true)
}
