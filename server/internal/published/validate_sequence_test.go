package published

import "testing"

func TestPublicationSequenceFormats(t *testing.T) {
	for _, tc := range []struct {
		format string
		valid  bool
	}{
		{"", true}, {"{yyyyMMdd}-{next}", true}, {"ORD-{yyyyMM}-{next:5}", true},
		{"{yyyyMM}{yyyyMMdd}{next:99}", true},
		{"{yyyy}", false}, {"{yyyymm}", false}, {"{yyyyMM", false}, {"{{yyyyMM}}", false},
		{"{next:0}", false}, {"{next:100}", false}, {"{next:05}", false},
		{"{yyyyMM}-$obj.nextval", false}, {"select {next}", false},
	} {
		t.Run(tc.format, func(t *testing.T) {
			rows := Snapshot{"sys_sequence": {{"id": 12, "vformat": tc.format, "isactive": "Y"}}}
			issues := validateSequenceFormats(rows)
			if tc.valid && len(issues) != 0 {
				t.Fatalf("valid format rejected: %+v", issues)
			}
			if !tc.valid && (len(issues) != 1 || issues[0].RecordTable != "sys_sequence" || issues[0].RecordID != 12 || issues[0].Field != "vformat") {
				t.Fatalf("missing publication error for sequence format: %+v", issues)
			}
		})
	}
}
