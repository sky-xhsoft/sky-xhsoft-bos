package published

import (
	"encoding/json"
	"slices"
	"strings"

	"xh-sky/server/internal/managedaction"
)

// upgradeUIEffectScripts converts a publication made before 1066: a ui
// action's effect key (ui_effect) becomes its script, as the migration did.
func upgradeUIEffectScripts(s Snapshot) {
	s["sys_column"] = slices.DeleteFunc(s["sys_column"], func(c map[string]any) bool {
		return integer(c["sys_table_id"]) == 15310 && strings.EqualFold(text(c["dbname"]), "ui_effect")
	})
	for _, a := range s["sys_action"] {
		key, present := a["ui_effect"]
		delete(a, "ui_effect")
		effect := strings.TrimSpace(text(key))
		if !present || a["actiontype"] != "ui" || effect == "" {
			continue
		}
		quoted, _ := json.Marshal(effect)
		a["scripts"] = "ui.effect(" + string(quoted) + ")"
	}
}

// uiActionScript is a ui action row's script. A draft validated before 1066
// (an upgrade replaying earlier migrations) still carries the effect key in
// ui_effect; it reads as the script 1066 converts it to.
func uiActionScript(a map[string]any) string {
	if effect := strings.TrimSpace(text(a["ui_effect"])); effect != "" {
		quoted, _ := json.Marshal(effect)
		return "ui.effect(" + string(quoted) + ")"
	}
	return text(a["scripts"])
}

// uiScriptIssue checks a ui action's JS: its syntax, the ui API members it
// calls and the registration of the effect it opens on its host form.
func uiScriptIssue(script, table string, active bool) string {
	_, err := managedaction.ParseUIScript(script)
	if err != nil {
		return err.Error()
	}
	key, effect, ok := managedaction.ScriptUIEffect(script, table)
	if !ok {
		return "界面效果 " + key + " 未登记或宿主不匹配"
	}
	if effect.Pending && active {
		return "界面效果 " + key + " 尚待核对，不能启用"
	}
	return ""
}

// uiScriptEffect is the registered effect of a ui action row on table.
func uiScriptEffect(a map[string]any, table string) (managedaction.UIEffect, bool) {
	if a["actiontype"] != "ui" {
		return managedaction.UIEffect{}, false
	}
	_, effect, ok := managedaction.ScriptUIEffect(uiActionScript(a), table)
	return effect, ok
}
