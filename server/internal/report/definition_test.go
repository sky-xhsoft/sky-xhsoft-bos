package report

import "testing"

func TestControlledDefinition(t *testing.T) {
	fields := []DefinitionField{{ID: 1, Key: "name", Type: "text"}, {ID: 2, Key: "amount", Type: "number"}}
	valid := func() Definition {
		return Definition{
			Dimensions: []Dimension{{ColumnLink: "sample.name", Position: "V", HideHTML: "N", Active: "Y"}},
			Facts:      []Fact{{ColumnID: 2, Description: "金额", Function: "SUM", ValueName: "TOTAL", Format: "#0.00", Active: "Y"}},
		}
	}
	if err := ValidateDefinition(valid(), "sample", fields); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		change func(*Definition)
	}{
		{"missing list", func(d *Definition) { d.Dimensions = nil }},
		{"SQL dimension", func(d *Definition) { d.Dimensions[0].ColumnLink = "name); drop table sample; --" }},
		{"foreign field", func(d *Definition) { d.Facts[0].ColumnID = 99 }},
		{"arbitrary expression", func(d *Definition) { d.Facts[0].UserFact = "sum(amount)" }},
		{"cyclic formula", func(d *Definition) { d.Facts[0].UserFact = "=TOTAL/2" }},
		{"missing function", func(d *Definition) { d.Facts[0].Function = "" }},
		{"text sum", func(d *Definition) { d.Facts[0].ColumnID = 1 }},
		{"unsupported function", func(d *Definition) { d.Facts[0].Function = "SQL" }},
		{"duplicate variable", func(d *Definition) { f := d.Facts[0]; f.ValueName = "total"; d.Facts = append(d.Facts, f) }},
		{"duplicate dimension", func(d *Definition) { d.Dimensions = append(d.Dimensions, d.Dimensions[0]) }},
		{"grade overflow", func(d *Definition) { d.Facts[0].Grade = 1000 }},
		{"unknown format", func(d *Definition) { d.Facts[0].Format = "<script>" }},
		{"unbounded dimensions", func(d *Definition) {
			for len(d.Dimensions) <= 32 {
				d.Dimensions = append(d.Dimensions, d.Dimensions[0])
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := valid()
			tc.change(&d)
			if ValidateDefinition(d, "sample", fields) == nil {
				t.Fatal("unsafe/invalid definition accepted")
			}
		})
	}
	for _, function := range []string{"SUM", "AVG", "MIN", "MAX", "COUNT", "VAR", "STDEV", "MEDIAN"} {
		d := valid()
		d.Facts[0].Function = function
		if err := ValidateDefinition(d, "sample", fields); err != nil {
			t.Fatal(err)
		}
	}
}
