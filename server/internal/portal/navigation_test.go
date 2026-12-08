package portal

import "testing"

func TestModuleDisplayAndSafeIcon(t *testing.T) {
	for _, d := range []string{"", "R0框架映射"} {
		if ModuleCaption("系统管理", d) != "系统管理" {
			t.Fatal(d)
		}
	}
	if ModuleCaption("NAME", "显示标题") != "显示标题" || ModuleCaption("NAME", "N") != "N" {
		t.Fatal("MDISP is not a boolean")
	}
	if ModuleIcon("/assets/f-download.svg") != "/assets/f-download.svg" {
		t.Fatal("local icon rejected")
	}
	for _, p := range []string{"https://remote.test/i", "//remote.test/i", "/assets/../api/me", "/assets/%2e%2e/api/me", "javascript:alert(1)", "/api/me"} {
		if ModuleIcon(p) != "" {
			t.Fatal(p)
		}
	}
}
