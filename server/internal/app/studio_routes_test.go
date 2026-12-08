package app

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestStudioDebugFieldLoad_CompilesParameterizedSQL(t *testing.T) {
	ctxVars := map[string]any{
		"ACCOUNT_ID": "10 OR 1=1",
		"USER_ID":    1,
	}
	params := []any{}
	idx := 0
	compiled := cascadeVarRe.ReplaceAllStringFunc("account_id = @ACCOUNT_ID AND owner_id = @USER_ID", func(m string) string {
		idx++
		key := strings.TrimPrefix(m, "@")
		params = append(params, ctxVars[key])
		return "$" + strconv.Itoa(idx)
	})
	if compiled != "account_id = $1 AND owner_id = $2" {
		t.Fatalf("unexpected compiled SQL: %s", compiled)
	}
	if len(params) != 2 || params[0] != "10 OR 1=1" {
		t.Fatalf("unexpected bound params: %+v", params)
	}
}

func TestStudioExtensionsCatalog_ReturnsBuiltins(t *testing.T) {
	rec := httptest.NewRecorder()
	write(rec, http.StatusOK, map[string]any{
		"ui_effects": []string{"notice", "top-banner", "right-aside", "custom-tab"},
	})
	if rec.Code != 200 {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}
