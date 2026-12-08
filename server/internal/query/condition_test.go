package query

import (
	"fmt"
	"strings"
	"testing"
)

type field struct {
	target Target
	ref    *Reference
}

func compile(f field, in string, split bool, base []any) (string, []any, error) {
	return Compile(f.target, f.ref, in, split, base)
}

func TestCompile(t *testing.T) {
	text := field{target: Target{Expr: `"name"`, Type: "text"}}
	upper := field{target: Target{Expr: `"name"`, Type: "text", Upper: true}}
	number := field{target: Target{Expr: `"orderno"`, Type: "number"}}
	date := field{target: Target{Expr: `"creationdate"`, Type: "date"}}
	ref := field{target: Target{Expr: `"name"`, Type: "text", Upper: true},
		ref: &Reference{Column: `"sys_table_id"`, Table: `"sys_table"`}}
	cases := []struct {
		f     field
		in    string
		split bool
		sql   string
		args  string
	}{
		// Text: contains by default; = exact; != not equal; * ? wildcards; % kept; IS / IN.
		{text, "abc", true, `"name"::text LIKE $1::text`, "[%abc%]"},
		{text, "=abc", true, `"name" = $1::text`, "[abc]"},
		{text, "＝abc", true, `"name" = $1::text`, "[abc]"},
		{text, "!=abc", true, `"name" <> $1::text`, "[abc]"},
		{text, "a*c", true, `"name"::text LIKE $1::text`, "[a%c]"},
		{text, "a?c", true, `"name"::text LIKE $1::text`, "[a_c]"},
		{text, "a%", true, `"name"::text LIKE $1::text`, "[a%]"},
		{text, "is null", true, `"name" IS NULL`, "[]"},
		{text, "IS NOT NULL", true, `"name" IS NOT NULL`, "[]"},
		{text, "in ('A','B')", true, `"name" IN ($1::text,$2::text)`, "[A B]"},
		// Space / comma split into OR terms; quotes keep one term.
		{text, "a b,c", true, `("name"::text LIKE $1::text OR "name"::text LIKE $2::text OR "name"::text LIKE $3::text)`, "[%a% %b% %c%]"},
		{text, `"a b"`, true, `"name"::text LIKE $1::text`, "[%a b%]"},
		{text, "a b", false, `"name"::text LIKE $1::text`, "[%a b%]"},
		{upper, "ab", true, `"name"::text LIKE $1::text`, "[%AB%]"},
		// Number: = by default; operators; ~ between; != ; IN.
		{number, "5", true, `"orderno" = $1::numeric`, "[5]"},
		{number, ">5", true, `"orderno" > $1::numeric`, "[5]"},
		{number, ">=5", true, `"orderno" >= $1::numeric`, "[5]"},
		{number, "<= 3", false, `"orderno" <= $1::numeric`, "[3]"},
		{number, "1~10", true, `"orderno" BETWEEN $1::numeric AND $2::numeric`, "[1 10]"},
		{number, "!=5", true, `"orderno" <> $1::numeric`, "[5]"},
		{number, "1 2", true, `("orderno" = $1::numeric OR "orderno" = $2::numeric)`, "[1 2]"},
		{number, "in (1,2)", true, `"orderno" IN ($1::numeric,$2::numeric)`, "[1 2]"},
		// Date: YYYYMMDD is the whole day; < uses end of day; ~ range to end of day.
		{date, "20260101", true, `"creationdate" BETWEEN $1::timestamp AND $2::timestamp`, "[2026-01-01 00:00:00 2026-01-01 23:59:59]"},
		{date, ">=20260101", true, `"creationdate" >= $1::timestamp`, "[2026-01-01 00:00:00]"},
		{date, "<20260101", true, `"creationdate" < $1::timestamp`, "[2026-01-01 23:59:59]"},
		{date, "20260101~20260131", true, `"creationdate" BETWEEN $1::timestamp AND $2::timestamp`, "[2026-01-01 00:00:00 2026-01-31 23:59:59]"},
		{date, "2026/01/02 08:30:00", true, `"creationdate" = $1::timestamp`, "[2026-01-02 08:30:00]"},
		// Reference: typed text matches the referenced table's AK (upper-cased there).
		{ref, "ad_t", true, `"sys_table_id" IN (SELECT id FROM "sys_table" WHERE "name"::text LIKE $1::text)`, "[%AD_T%]"},
	}
	for _, c := range cases {
		sql, args, err := compile(c.f, c.in, c.split, nil)
		if err != nil {
			t.Fatalf("%q: %v", c.in, err)
		}
		if sql != c.sql || fmt.Sprint(args) != c.args {
			t.Errorf("%q:\n got %s %v\nwant %s %s", c.in, sql, args, c.sql, c.args)
		}
	}
	// More than 20 terms become IN.
	many := strings.Repeat("x ", 21)
	sql, args, err := compile(text, many, true, nil)
	if err != nil || !strings.HasPrefix(sql, `"name" IN (`) || len(args) != 21 {
		t.Fatal("more than 20 terms", sql, err)
	}
	// Parameters continue after existing ones.
	sql, _, _ = compile(number, "5", true, []any{"x"})
	if sql != `"orderno" = $2::numeric` {
		t.Fatal("offset", sql)
	}
	for _, bad := range []struct {
		f  field
		in string
	}{{number, "abc"}, {number, ">x"}, {date, "2026xx"}, {text, "is something"}, {text, "in 1,2"}} {
		if _, _, err := compile(bad.f, bad.in, true, nil); err == nil {
			t.Errorf("%q accepted", bad.in)
		}
	}
}
