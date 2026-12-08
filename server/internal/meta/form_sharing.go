package meta

import (
	"encoding/json"
	"errors"
	"strings"
)

const SharedFormKey = "cross_tenant_shared"

// CrossTenantShared reads the explicit boolean in SYS_TABLE.PROPS. Other
// historical property values have no bearing on tenant isolation.
func CrossTenantShared(props string) (bool, error) {
	if !strings.HasPrefix(strings.TrimSpace(props), "{") {
		return false, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(props), &fields); err != nil {
		return false, errors.New("表单属性 JSON 无效")
	}
	switch string(fields[SharedFormKey]) {
	case "true":
		return true, nil
	case "", "false":
		return false, nil
	default:
		return false, errors.New("跨租户共享标记须为布尔值")
	}
}

// WithFormSharing changes only the reserved top-level property. Leave other
// values verbatim when no merge is needed, including legacy non-object props.
func WithFormSharing(props string, shared bool) (string, error) {
	raw := strings.TrimSpace(props)
	var fields map[string]json.RawMessage
	switch {
	case strings.HasPrefix(raw, "{"):
		if err := json.Unmarshal([]byte(raw), &fields); err != nil {
			return "", errors.New("表单属性 JSON 无效")
		}
	case !shared:
		return props, nil
	case raw == "" || raw == "null":
		fields = map[string]json.RawMessage{}
	default:
		return "", errors.New("共享表单的扩展属性须为 JSON 对象")
	}
	if shared {
		if string(fields[SharedFormKey]) == "true" {
			return props, nil
		}
		fields[SharedFormKey] = json.RawMessage("true")
	} else {
		if _, ok := fields[SharedFormKey]; !ok {
			return props, nil
		}
		delete(fields, SharedFormKey)
	}
	result, err := json.Marshal(fields)
	return string(result), err
}
