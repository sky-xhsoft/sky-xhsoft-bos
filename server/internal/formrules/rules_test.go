package formrules

import (
	"strings"
	"testing"
)

func TestG2RuleCompiler(t *testing.T) {
	stock := Form{Name: "stock", Tenant: true, Fields: map[string]Field{
		"name": {Kind: "text"}, "qty": {Kind: "number"}, "owner_id": {Kind: "number", Target: "party"},
		"account": {Kind: "number", Target: "party"}, "start_at": {Kind: "date"}, "end_at": {Kind: "date"}, "file": {Display: "file"},
	}}
	forms := map[string]Form{"stock": stock, "party": {Name: "party", Tenant: true, Fields: map[string]Field{"parent_id": {Kind: "number", Target: "party"}, "cap": {Kind: "number"}}}}
	cases := []struct {
		kind                    string
		fields, partition, path []string
		opts                    Options
		bad                     bool
	}{
		{"required", []string{"name"}, nil, nil, Options{}, false},
		{"exactly_one", []string{"owner_id", "account"}, nil, nil, Options{}, false},
		{"date_order", []string{"start_at", "end_at"}, nil, nil, Options{}, false},
		{"attachment_type", []string{"file"}, nil, nil, Options{MIME: []string{"application/pdf"}}, false},
		{"range", []string{"qty"}, nil, nil, Options{Min: "0", ExclusiveMin: true, Max: "100"}, false},
		{"reference_equal", []string{"account"}, nil, []string{"owner_id", "parent_id"}, Options{}, false},
		{"count_limit", nil, []string{"account"}, []string{"account", "cap"}, Options{}, false},
		{"sum_limit", []string{"qty"}, []string{"account"}, nil, Options{Max: "55.01"}, false},
		{"range", []string{"qty"}, nil, nil, Options{Min: "1", Max: "1", ExclusiveMax: true}, true},
		{"date_order", []string{"owner_id", "end_at"}, nil, nil, Options{}, true},
		{"reference_equal", []string{"name"}, nil, []string{"owner_id", "secret"}, Options{}, true},
		{"count_limit", nil, nil, []string{"owner_id", "cap"}, Options{Max: "12"}, true},
		{"required", []string{"qty);--"}, nil, nil, Options{}, true},
	}
	for _, tt := range cases {
		t.Run(tt.kind, func(t *testing.T) {
			r := Rule{Code: "test", Event: "save", Assertion: tt.kind, Fields: tt.fields, Partition: tt.partition, Path: tt.path, Options: tt.opts,
				ErrorField: "name", Message: "错误", Condition: []Condition{{Field: "name", Op: "eq", Value: "a' OR true --"}}}
			p, err := Compile(forms, "stock", Validation, r)
			if (err != nil) != tt.bad {
				t.Fatalf("compile: %v", err)
			}
			if err == nil && (strings.Contains(p.Predicate, r.Condition[0].Value) || !strings.Contains(p.Predicate, "$2")) {
				t.Fatal(p.Predicate)
			}
		})
	}
	r := Rule{Code: "key", Fields: []string{"name"}, Partition: []string{"account"}, ErrorField: "name", Message: "重复"}
	p, err := Compile(forms, "stock", Unique, r)
	if err != nil || !p.Serialize || !strings.Contains(p.GroupScan, "sys_client_id") {
		t.Fatal(p, err)
	}
}
