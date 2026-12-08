package app

import (
	"context"
	"net/url"
	"testing"
)

// R4 C3: SUMMETHOD=sum is published on the field, and ?subtotal=1 returns the sum over the
// whole filtered query (not only the page).
func TestListSubtotal(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	const column = "sys_table_id=10010 and dbname='ORDERNO'"
	if _, err := c.db.Exec(ctx, "update sys_column set summethod='sum' where "+column); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = c.db.Exec(ctx, "update sys_column set summethod=null where "+column) })
	var m Model
	c.json("GET", "/meta/sys_table", nil, 200, &m)
	var configured string
	if err := c.db.QueryRow(ctx, "select mask from sys_table where name='SYS_TABLE'").Scan(&configured); err != nil {
		t.Fatal(err)
	}
	if m.ConfiguredMask != configured {
		t.Fatalf("configuration mask lost: %q want %q", m.ConfiguredMask, configured)
	}
	if f := m.field("orderno"); f == nil || f.SumMethod != "sum" {
		t.Fatalf("summethod not published %+v", f)
	}
	var want float64
	if err := c.db.QueryRow(ctx, "select coalesce(sum(orderno),0) from sys_table where name like 'SYS_%'").Scan(&want); err != nil {
		t.Fatal(err)
	}
	filter := url.QueryEscape(`{"name":{"input":"SYS_*"}}`)
	var out map[string]any
	c.json("GET", "/data/sys_table?page_size=2&subtotal=1&filter="+filter, nil, 200, &out)
	totals, ok := out["subtotal"].(map[string]any)
	if !ok || number(totals["orderno"]) != int64(want) {
		t.Fatalf("subtotal %v want %v", out["subtotal"], want)
	}
	var only map[string]any
	c.json("GET", "/data/sys_table?subtotal=only&filter="+filter, nil, 200, &only)
	if totals, ok := only["subtotal"].(map[string]any); !ok || number(totals["orderno"]) != int64(want) {
		t.Fatalf("subtotal-only %v want %v", only, want)
	}
	if len(only) != 1 {
		t.Fatalf("aggregate must not return/reload rows: %v", only)
	}
	var plain map[string]any
	c.json("GET", "/data/sys_table?page_size=2", nil, 200, &plain)
	if _, ok := plain["subtotal"]; ok {
		t.Fatal("subtotal returned without request")
	}
}

// CX-5: the simplified number type must retain its declared precision for subtotal display.
func TestSubtotalColumnTypes(t *testing.T) {
	c := newAPITest(t)
	var model Model
	c.json("GET", "/meta/q4_test_fields", nil, 200, &model)
	for key, want := range map[string]string{"qty": "NUMBER(10)", "amount": "NUMBER(12,2)", "score": "NUMBER(10)"} {
		f := model.field(key)
		if f == nil || f.Type != "number" || f.ColType != want || f.SumMethod != "sum" {
			t.Fatalf("%s precision metadata: %+v, want %s", key, f, want)
		}
	}
}

func TestSubtotalLegacyOptions(t *testing.T) {
	c := newAPITest(t)
	var values []string
	if err := c.db.QueryRow(context.Background(),
		"select array_agg(value order by value) from sys_limitvalue where sys_limitvalue_group_id=141 and isactive='Y'").Scan(&values); err != nil {
		t.Fatal(err)
	}
	if len(values) != 1 || values[0] != "sum" {
		t.Fatalf("原系统统计方法应只有sum：%v", values)
	}
}

// A direct aggregate request cannot bypass the ISBIG guard, even when the UI skips it.
func TestSubtotalOnlyBigTableGuard(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	var old string
	if err := c.db.QueryRow(ctx, "select coalesce(isbig,'N') from sys_table where name='Q4_TEST_FIELDS'").Scan(&old); err != nil {
		t.Fatal(err)
	}
	if _, err := c.db.Exec(ctx, "update sys_table set isbig='Y' where name='Q4_TEST_FIELDS'"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = c.db.Exec(ctx, "update sys_table set isbig=$1 where name='Q4_TEST_FIELDS'", old) })
	var blocked map[string]any
	c.json("GET", "/data/q4_test_fields?subtotal=only", nil, 200, &blocked)
	if blocked["message"] != bigTableMessage || blocked["subtotal"] != nil {
		t.Fatalf("unfiltered big aggregate: %v", blocked)
	}
	var filtered map[string]any
	c.json("GET", "/data/q4_test_fields?subtotal=only&filter="+url.QueryEscape(`{"name":{"input":"字段*"}}`), nil, 200, &filtered)
	if filtered["subtotal"] == nil || filtered["message"] != nil {
		t.Fatalf("filtered aggregate: %v", filtered)
	}
}
