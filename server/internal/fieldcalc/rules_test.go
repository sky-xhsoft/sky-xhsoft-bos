package fieldcalc

import (
	"slices"
	"strings"
	"testing"
	"xh-sky/server/internal/formrules"
)

func TestG4ExpressionAndGraph(t *testing.T) {
	f := formrules.Form{Name: "item", Storage: "item", Fields: map[string]formrules.Field{
		"result": {Kind: "number"}, "quantity": {Kind: "number"}, "price": {Kind: "number"}, "flag": {Kind: "text"},
	}}
	forms := map[string]formrules.Form{"item": f}
	compile := func(expr string) (Plan, error) {
		return Compile(forms, 1, "item", "result", Definition{Mode: "formula", Timing: "save", Expression: expr}, nil)
	}
	p, err := compile(`choose(flag == "O'Reilly",round(quantity * price / 100,2),coalesce(price,0))`)
	if err != nil || strings.Contains(p.ValueSQL, "O'Reilly") || !slices.Contains(p.Arguments, "O'Reilly") ||
		!slices.Equal(p.Dependencies, []string{"item.flag", "item.price", "item.quantity"}) {
		t.Fatal(p, err)
	}
	for _, bad := range []string{"pg_sleep(10)", "quantity; delete from item", "price + flag", "param.missing", "choose(true,price,flag)", "quantity[0]", "price /* ignored */ + not_a_field", "round(price,999)"} {
		if _, e := compile(bad); e == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	p1, _ := compile("quantity * price")
	p2 := Plan{Form: "parent", Target: "total", Dependencies: []string{p1.Key()}}
	p3 := Plan{Form: "parent", Target: "due", Dependencies: []string{p2.Key()}}
	got, e := Order([]Plan{p3, p2, p1})
	if e != nil || got[2].Key() != p3.Key() {
		t.Fatal(got, e)
	}
	p1.Dependencies = append(p1.Dependencies, p3.Key())
	if _, e := Order([]Plan{p3, p2, p1}); e == nil {
		t.Fatal("cross-form cycle accepted")
	}
}
func TestG4ParameterTypes(t *testing.T) {
	f := formrules.Form{Name: "item", Tenant: true}
	for _, tc := range []struct {
		k, v string
		ok   bool
	}{{"N", "0", true}, {"N", "1e30", false}, {"B", "Y", true}, {"B", "off", false}, {"D", "2027-02-29", false}, {"S", "", true}} {
		err := (Parameter{Type: tc.k, Value: &tc.v}).Validate("threshold", f)
		if (err == nil) != tc.ok {
			t.Fatal(tc, err)
		}
	}
	if err := (Parameter{Type: "N", TenantParameter: "cap"}).Validate("threshold", formrules.Form{Name: "global"}); err == nil {
		t.Fatal("tenantless binding accepted")
	}
}
