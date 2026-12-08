package catalog

import "testing"

type testForms map[string]map[string]bool

func (f testForms) HasTable(table string) bool       { return f[table] != nil }
func (f testForms) HasColumn(table, key string) bool { return f[table][key] }

// H11c: publication judges url form targets against the candidate forms, so a
// command line publish (no loaded process registry) accepts CRM follow-up actions.
func TestBindableURLActionUsesCandidateForms(t *testing.T) {
	forms := testForms{"crm_quote": {"opportunity_id": true, "quote_state": true}}
	row := func(content string) map[string]any {
		return map[string]any{"name": "A", "displaytype": "objmenuitem", "actiontype": "url", "scripts": content}
	}
	for content, want := range map[string]bool{
		"new:crm_quote": true,
		"list:crm_quote?opportunity_id=$OBJECTID$&quote_state=ACCEPTED": true,
		"table:crm_quote":                  true,
		"new:crm_missing":                  false,
		"new:crm_quote?opportunity_id=1":   false,
		"list:crm_quote":                   false,
		"list:crm_quote?superseded_flag=N": false,
	} {
		if got := bindableAction(row(content), "crm_opportunity", forms); got != want {
			t.Errorf("%s: got %v want %v", content, got, want)
		}
	}
	bad := row("new:crm_quote")
	bad["displaytype"] = "nowhere"
	if bindableAction(bad, "crm_opportunity", forms) {
		t.Fatal("unknown placement accepted")
	}
}
