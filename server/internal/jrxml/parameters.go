package jrxml

import "fmt"

type ParameterInfo struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Default any    `json:"default"`
}

func systemParameter(s string) bool {
	return s == "objectid" || s == "userid" || s == "user" || s == "sys_client_id"
}
func parameterKind(class string) (string, error) {
	switch class {
	case "java.lang.String":
		return "string", nil
	case "java.lang.Boolean":
		return "boolean", nil
	case "java.lang.Integer", "java.lang.Long", "java.lang.Double", "java.lang.Float", "java.math.BigDecimal", "java.lang.Number":
		return "number", nil
	default:
		return "", fmt.Errorf("不支持参数类型 %s；仅支持字符串、数字和布尔", class)
	}
}
func (r *Report) Parameters() []ParameterInfo {
	out := []ParameterInfo{}
	env := environment{params: map[string]any{}, vars: map[string]any{}, fields: map[string]any{}}
	for _, p := range r.parameters {
		kind, _ := parameterKind(p.class)
		var value any
		if p.expr != nil {
			value, _ = p.expr.eval(env)
		}
		env.params[p.name] = value
		if p.prompt && !systemParameter(p.name) {
			out = append(out, ParameterInfo{Name: p.name, Kind: kind, Default: value})
		}
	}
	return out
}
func (r *Report) ValidateParameters(values map[string]any) error {
	for name, value := range values {
		if systemParameter(name) {
			return fmt.Errorf("不能覆盖系统参数：%s", name)
		}
		found := false
		for _, p := range r.parameters {
			if p.name == name {
				found = true
				if !p.prompt {
					return fmt.Errorf("参数不允许输入：%s", name)
				}
				if value == nil {
					break
				}
				kind, _ := parameterKind(p.class)
				switch kind {
				case "string":
					if _, ok := value.(string); !ok {
						return fmt.Errorf("参数 %s 必须为字符串", name)
					}
				case "boolean":
					if _, ok := value.(bool); !ok {
						return fmt.Errorf("参数 %s 必须为布尔值", name)
					}
				case "number":
					if _, ok := decimal(value); !ok {
						return fmt.Errorf("参数 %s 必须为有限十进制数", name)
					}
				}
				break
			}
		}
		if !found {
			return fmt.Errorf("模板未声明参数：%s", name)
		}
	}
	return nil
}
