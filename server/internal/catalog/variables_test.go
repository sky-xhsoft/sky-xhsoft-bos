package catalog

import "testing"

// QueryUtils.replaceVariables: case-insensitive names, unknown variables stay.
func TestSessionVariablesReplace(t *testing.T) {
	vars := SessionVariables{"$SYS_CLIENT_ID$": "37", "$SYSDATENUM$": "20261114"}
	cases := map[string]string{
		"$sys_client_id$":           "37",
		"$SYSDATENUM$":              "20261114",
		"x=$USER_STORE$":            "x=$USER_STORE$",
		"a$b":                       "a$b",
		"$X$-$SYSDATENUM$":          "$X$-20261114",
		"price $ 5 $SYS_CLIENT_ID$": "price $ 5 37",
	}
	for in, want := range cases {
		if got := vars.Replace(in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
	if !Unresolved("$USER_STORE$") || Unresolved("37") {
		t.Fatal("unresolved check")
	}
}
