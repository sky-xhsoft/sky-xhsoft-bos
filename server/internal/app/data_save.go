package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func validateType(f Field, value any) (any, error) {
	switch f.Type {
	case "number":
		s := str(value)
		if !regexp.MustCompile(`^-?\d+(\.\d+)?$`).MatchString(s) {
			return nil, fail(422, f.Label+"必须是数字")
		}
		if f.Reference > 0 {
			n, e := strconv.ParseInt(s, 10, 64)
			if e != nil || n < 1 {
				return nil, fail(422, f.Label+"引用无效")
			}
		}
		return s, nil
	case "date":
		s := str(value)
		if f.DateTime {
			// Legacy unzoned values still use UTC; current clients send an explicit offset.
			for _, layout := range []string{
				time.RFC3339Nano, "2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02",
			} {
				if timestamp, err := time.Parse(layout, s); err == nil {
					return timestamp, nil
				}
			}
			return nil, fail(422, f.Label+"日期时间无效")
		}
		if _, e := time.Parse("2006-01-02", s); e != nil {
			if _, e = time.Parse(time.RFC3339, s); e != nil {
				return nil, fail(422, f.Label+"日期无效")
			}
		}
		return s, nil
	default:
		s, ok := value.(string)
		if !ok && f.DisplayType == "json-form" {
			if object, isObject := value.(map[string]any); isObject {
				encoded, err := json.Marshal(object)
				if err != nil {
					return nil, fail(422, f.Label+"不是有效的 JSON 对象")
				}
				s, ok = string(encoded), true
			}
		}
		if !ok {
			return nil, fail(422, f.Label+"必须是文本")
		}
		// ISUPPERCASE belongs to DirectColumnObtain; PwdColumnObtain returns the
		// original password text without case conversion.
		if f.Uppercase && f.Obtain != "password" {
			s = strings.ToUpper(s)
		}
		if f.DisplayType == "richtext" {
			s = sanitizeRichtext(s)
			if f.Required && s == "" {
				return nil, fail(422, f.Label+"为必填项")
			}
		}
		if f.DisplayType == "xml" {
			if err := xmlDisplayError(s); err != nil {
				return nil, fail(422, f.Label+err.Error())
			}
		}
		if f.DisplayType == "json-form" && s != "" {
			var object map[string]any
			if json.Unmarshal([]byte(s), &object) != nil || object == nil {
				return nil, fail(422, f.Label+"必须是 JSON 对象")
			}
		}
		if f.DisplayType == "json" && s != "" {
			var parsed json.RawMessage
			if err := json.Unmarshal([]byte(s), &parsed); err != nil {
				if syntax, ok := err.(*json.SyntaxError); ok {
					return nil, fail(422, fmt.Sprintf("%s不是有效的 JSON：第%d字节，%s", f.Label, syntax.Offset, syntax.Error()))
				}
				return nil, fail(422, f.Label+"不是有效的 JSON："+err.Error())
			}
		}
		if f.MaxLength > 0 && len([]rune(s)) > f.MaxLength {
			return nil, fail(422, f.Label+"超出最大长度")
		}
		// DisplaySetting image/file: only web addresses and
		// uploaded files are stored (no javascript:/data: or other schemes).
		if (f.DisplayType == "image" || f.DisplayType == "file") && s != "" && !validImageValue(s) {
			return nil, fail(422, f.Label+"必须是 http/https 地址或上传的文件")
		}
		if f.Regex != "" {
			re, e := regexp.Compile(f.Regex)
			if e != nil {
				return nil, fail(422, f.Label+"校验规则尚未迁移")
			}
			if !re.MatchString(s) {
				if f.ErrMsg != "" {
					return nil, fail(422, f.ErrMsg)
				}
				return nil, fail(422, f.Label+"格式无效")
			}
		}
		return s, nil
	}
}

func (a *App) save(w http.ResponseWriter, r *http.Request) error {
	update := r.Method == "PATCH"
	action := "A"
	if update {
		action = "M"
	}
	m, e := a.load(r, action)
	if e != nil {
		return e
	}
	var body map[string]any
	if e = decode(w, r, &body); e != nil {
		return e
	}
	if body == nil {
		return fail(400, "对象不能为空")
	}
	var id int64
	if update {
		id, e = rowID(r.PathValue("id"))
		if e != nil {
			return e
		}
	}
	parent, pid, e := a.parent(r, m)
	if e != nil {
		return e
	}
	tx, e := a.db(r.Context()).Begin(r.Context())
	if e != nil {
		return e
	}
	defer tx.Rollback(r.Context())
	id, e = a.saveWithinTx(r, tx, m, id, body, parent, pid, mutationOptions{})
	if e != nil {
		return e
	}
	if e = tx.Commit(r.Context()); e != nil {
		return e
	}
	status := 201
	if update {
		status = 200
	}
	result := map[string]any{"id": id}
	// Saved out of the table's FILTER (e.g. 职称 “可用” unticked): no longer listed, so the
	// page closes the record instead of reloading it.
	if a.authorizeRecord(r, m.Name, "Q", id) != nil {
		result["exited_view"] = true
	}
	write(w, status, result)
	return nil
}
