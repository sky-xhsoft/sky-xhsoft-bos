package meta

import "regexp"

type StageBinding struct {
	Key      string `json:"key"`
	ActionID int64  `json:"action_id,omitempty"`
	Result   string `json:"result"`
}

type BindingDefinition struct {
	Roles         map[string]string `json:"roles"`
	Programs      []StageBinding    `json:"programs,omitempty"`
	ManagedSubmit bool              `json:"managed_submit,omitempty"`
}

// KernelStagePrograms have fixed outcomes and no business side effects.
func KernelStagePrograms() map[string]string {
	return map[string]string{"demo.accept": "A", "demo.reject": "R", "demo.wait": "W"}
}

var stageKey = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{0,99}$`)

func (b StageBinding) Valid() bool {
	return stageKey.MatchString(b.Key) && b.ActionID > 0 && (b.Result == "A" || b.Result == "R" || b.Result == "W")
}
