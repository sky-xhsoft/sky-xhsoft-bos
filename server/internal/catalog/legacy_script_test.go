package catalog

import (
	"reflect"
	"testing"
)

// Scripts as written in the original's SYS_ACTION.SCRIPTS (config export).
func TestParseLegacyScript(t *testing.T) {
	cases := map[string][]ScriptStep{
		"pc.navigate('15435')":                  {{Kind: "navigate", Table: "15435"}},
		"pc.navigate('SYS_TABLE@ifr')":          {{Kind: "navigate", Table: "SYS_TABLE"}},
		"popup_window('/html/prg/reginfo.jsp')": {{Kind: "open", URL: "/html/prg/reginfo.jsp"}},
		"showObject('/groups/permission_copy.jsp',820,500)": {
			{Kind: "open", URL: "/groups/permission_copy.jsp"}},
		"showDialog('/fei/changekey.jsp',400,300,false)":         {{Kind: "open", URL: "/fei/changekey.jsp"}},
		"art.dialog.open('/a.jsp?id=1', {width:790,title:'导入'})": {{Kind: "open", URL: "/a.jsp?id=1"}},
		"javascript:gc.refreshGrid(); alert(\"完成\")":             {{Kind: "refresh"}, {Kind: "message", Text: "完成"}},
		"window.open('https://example.com','_blank')":            {{Kind: "open", URL: "https://example.com", Target: "_blank"}},
	}
	for script, want := range cases {
		got, err := ParseLegacyScript(script)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v %v", script, got, err)
		}
	}
	for _, script := range []string{
		"var options={width:790}; art.dialog.open(url, options)",
		"eval('x')",
		"alert('a'+document.cookie)",
		"pc.navigate(x)",
		"if(a){alert('x')}",
		"",
	} {
		if _, err := ParseLegacyScript(script); err == nil {
			t.Errorf("accepted %q", script)
		}
	}
}
