package report

import (
	"context"
	"database/sql"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestCubeArchiveMatchesViewerSchema(t *testing.T) {
	ctx := context.Background()
	product, color, quarter, hours, count := "客户甲", "配件", "2026-Q4", "4.25", "1"
	cube := Cube{
		Name: "销售额 -tzip $(ignored)",
		Dimensions: []Dimension{
			{ID: 10, Description: "客户", Position: "V", HideHTML: "N", Order: 10},
			{ID: 20, Description: "学科", Position: "H", HideHTML: "Y", Order: 20},
			{ID: 30, Description: "学期", Position: "P", HideHTML: "N", Order: 30},
		},
		Facts: []Fact{
			{ID: 50, ColumnID: 905, Description: "销售额", Function: "SUM", ValueName: "HOURS", Format: "#0.00", Grade: 2, Order: 10},
			{ID: 60, ColumnID: 906, Description: "人数", Function: "COUNT", Order: 20},
			{ID: 70, Description: "加权", ValueName: "WEIGHTED", UserFact: "=HOURS*2", Order: 30},
		},
		ValueColumns: []int64{905, 906},
	}
	info := CubeInfo{RunID: 9001, Grade: 3, Owner: "管理员", Filter: "教学班级：一班", ServerURL: "https://xhsky.example",
		Created: time.Date(2026, 11, 18, 12, 13, 14, 0, time.UTC)}
	rows := [][]*string{{&product, &color, &quarter, &hours, &count}, {nil, &color, &quarter, nil, nil}}
	i := 0
	archive, snapshot, rowCount, err := SaveCube(ctx, cube, info, func() ([]*string, error) {
		if i == len(rows) {
			return nil, io.EOF
		}
		row := rows[i]
		i++
		return row, nil
	})
	if err != nil || rowCount != 2 {
		t.Fatalf("save cube: %d, %v", rowCount, err)
	}
	decoded, err := ReadCube(snapshot)
	if err != nil || decoded.SourceRows != 2 || !reflect.DeepEqual(decoded.Dimensions, cube.Dimensions) ||
		!reflect.DeepEqual(decoded.Facts, cube.Facts) ||
		string(decoded.Rows) != `[["客户甲","配件","2026-Q4","4.25","1"],[null,"配件","2026-Q4",null,null]]` {
		t.Fatalf("incorrect browser snapshot: %+v, %v", decoded, err)
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "download.cus")
	if err = os.WriteFile(file, archive, 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"t", "--", file}, {"x", "-y", "-o" + dir, "--", file}} {
		if out, err := exec.Command("/usr/bin/7z", args...).CombinedOutput(); err != nil {
			t.Fatalf("7z %v: %v\n%s", args, err, out)
		}
	}
	out, err := exec.Command("/usr/bin/7z", "l", "-slt", "--", file).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Type = 7z") || !strings.Contains(string(out), "Method = LZMA:") ||
		!strings.Contains(string(out), "Path = report.cus.sdb") {
		t.Fatalf("incorrect archive format: %v\n%s", err, out)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 2 {
		t.Fatalf("expected a single extracted file: %v, %v", files, err)
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, cubeDatabase))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	selectData := `select "D10","D20","D30","HOURS","M60","WEIGHTED" from ad_cxtab_data`
	for _, test := range []struct {
		table, names string
		rows         [][]any
	}{
		{"ad_cxtab", "piid,name,filter,owner,creationdate,rowcnt,usr_sgrade,sql",
			[][]any{{int64(9001), cube.Name, info.Filter, info.Owner, "2026/11/18 12:13:14", int64(2), int64(3), selectData}}},
		{"re_cxtab_dimension", "id,description,position_,hidehtml,orderno,isactive", [][]any{
			{int64(10), "客户", "V", "N", int64(10), "Y"},
			{int64(20), "学科", "H", "Y", int64(20), "Y"},
			{int64(30), "学期", "P", "N", int64(30), "Y"},
		}},
		{"re_cxtab_fact", "id,description,function_,userfact,valuename,valueformat,sgrade,orderno,isactive", [][]any{
			{int64(50), "销售额", "SUM", nil, "HOURS", "#0.00", int64(2), int64(10), "Y"},
			{int64(60), "人数", "COUNT", nil, nil, nil, int64(0), int64(20), "Y"},
			{int64(70), "加权", "SUM", "=HOURS*2", "WEIGHTED", nil, int64(0), int64(30), "Y"},
		}},
		{"ad_cxtab_param", "name,description,value", [][]any{{"serverurl", "服务器地址", info.ServerURL}}},
		{"ad_cxtab_data", "D10,D20,D30,HOURS,M60,WEIGHTED", [][]any{
			{product, color, quarter, 4.25, float64(1), nil},
			{"", color, quarter, nil, nil, nil},
		}},
	} {
		t.Run(test.table, func(t *testing.T) {
			result, err := db.Query("select * from " + test.table + " order by rowid")
			if err != nil {
				t.Fatal(err)
			}
			defer result.Close()
			columns, err := result.ColumnTypes()
			if err != nil {
				t.Fatal(err)
			}
			if len(columns) != len(test.rows[0]) {
				t.Fatalf("unexpected column count: %v", columns)
			}
			names := strings.Split(test.names, ",")
			for i, column := range columns {
				if column.Name() != names[i] {
					t.Fatalf("column %d: got %s; want %s", i, column.Name(), names[i])
				}
			}
			var all [][]any
			for result.Next() {
				values, args := make([]any, len(columns)), make([]any, len(columns))
				for i := range args {
					args[i] = &values[i]
				}
				if err = result.Scan(args...); err != nil {
					t.Fatal(err)
				}
				all = append(all, values)
			}
			if result.Err() != nil || !reflect.DeepEqual(all, test.rows) {
				t.Fatalf("got %#v; want %#v; err %v", all, test.rows, result.Err())
			}
		})
	}
	var encoding, status string
	if err = db.QueryRow("pragma encoding").Scan(&encoding); err != nil || encoding != "UTF-8" {
		t.Fatalf("encoding: %s, %v", encoding, err)
	}
	if err = db.QueryRow("pragma integrity_check").Scan(&status); err != nil || status != "ok" {
		t.Fatalf("integrity: %s, %v", status, err)
	}
}

func TestCubeCommandFixedAndCleansUp(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	t.Setenv("PATH", dir)
	cmd := cubeCommand(ctx, dir)
	want := []string{"/usr/bin/7zr", "a", "-t7z", "-m0=LZMA", "-mx=5", "-mmt=1", "-bd", "-y", "--", "report.cus", "report.cus.sdb"}
	if cmd.Path != want[0] || cmd.Dir != dir || !reflect.DeepEqual(cmd.Args, want) ||
		!reflect.DeepEqual(cmd.Env, []string{"LANG=C", "LC_ALL=C", "TZ=UTC"}) {
		t.Fatalf("unsafe command configuration: %+v", cmd)
	}
	cancel()
	if err := cmd.Run(); err != context.Canceled {
		t.Fatalf("canceled command should not run: %v", err)
	}
	_, _, _, err := SaveCube(ctx, Cube{}, CubeInfo{}, func() ([]*string, error) { return nil, io.EOF })
	if err == nil {
		t.Fatal("canceled cube should not succeed")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("temp files after failure: %v, %v", entries, err)
	}
}
