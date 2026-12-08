package report

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const (
	cubeArchive  = "report.cus"
	cubeDatabase = "report.cus.sdb"
	cubeDataMax  = 64 << 20
)

// Cube holds the authorized query projection in dimension order, then numeric
// fields. The snapshot keeps the decimal text so a second aggregation is exact.
type Cube struct {
	Name         string          `json:"name"`
	Dimensions   []Dimension     `json:"dimensions"`
	Facts        []Fact          `json:"facts"`
	ValueColumns []int64         `json:"value_columns"`
	Rows         json.RawMessage `json:"rows"`
	SourceRows   int64           `json:"source_rows"`
	// Query-time capability for reusing an original numeric value as a dimension.
	NumericMembers map[int64]bool `json:"-"`
}

type CubeInfo struct {
	RunID                    int64
	Grade                    int
	Owner, Filter, ServerURL string
	Created                  time.Time
}

var ErrCubeSize = errors.New("透视明细超过 64 MiB，请缩小过滤范围")

// SaveCube creates a single-member 7z archive and a separate online snapshot.
// next returns io.EOF after the last row and must yield strings or SQL NULL.
func SaveCube(ctx context.Context, cube Cube, info CubeInfo, next func() ([]*string, error)) ([]byte, []byte, int64, error) {
	dir, err := os.MkdirTemp("", "xh-sky-cube-")
	if err != nil {
		return nil, nil, 0, err
	}
	defer os.RemoveAll(dir)
	if err = writeCubeDatabase(ctx, filepath.Join(dir, cubeDatabase), &cube, info, next); err != nil {
		return nil, nil, 0, err
	}
	var snapshot bytes.Buffer
	zip := gzip.NewWriter(&snapshot)
	if err = json.NewEncoder(zip).Encode(cube); err != nil {
		return nil, nil, 0, err
	}
	if err = zip.Close(); err != nil {
		return nil, nil, 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err = cubeCommand(ctx, dir).Run(); err != nil {
		return nil, nil, 0, fmt.Errorf("pack cube: %w", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, cubeArchive))
	return data, snapshot.Bytes(), cube.SourceRows, err
}

func cubeCommand(ctx context.Context, dir string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "/usr/bin/7zr", "a", "-t7z", "-m0=LZMA", "-mx=5", "-mmt=1", "-bd", "-y", "--", cubeArchive, cubeDatabase)
	cmd.Dir = dir
	cmd.Env = []string{"LANG=C", "LC_ALL=C", "TZ=UTC"}
	return cmd
}

func ReadCube(snapshot []byte) (Cube, error) {
	var cube Cube
	zip, err := gzip.NewReader(bytes.NewReader(snapshot))
	if err != nil {
		return cube, err
	}
	defer zip.Close()
	// Metadata is bounded by the template constraints and is additional to Rows.
	data, err := io.ReadAll(io.LimitReader(zip, cubeDataMax+(1<<20)))
	if err != nil {
		return cube, err
	}
	err = json.Unmarshal(data, &cube)
	return cube, err
}

const cubeSchema = `
	create table ad_cxtab (piid,name,filter,owner,creationdate,rowcnt,usr_sgrade,sql);
	create table re_cxtab_dimension (id,description,position_,hidehtml,orderno,isactive);
	create table re_cxtab_fact (id,description,function_,userfact,valuename,valueformat,sgrade,orderno,isactive);
	create table ad_cxtab_param (name,description,value);
`

func writeCubeDatabase(ctx context.Context, path string, cube *Cube, info CubeInfo, next func() ([]*string, error)) error {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, cubeSchema); err != nil {
		return err
	}
	cols := make([]string, 0, len(cube.Dimensions)+len(cube.Facts))
	names := map[string]bool{}
	for _, d := range cube.Dimensions {
		key := fmt.Sprintf("D%d", d.ID)
		cols = append(cols, key)
		names[key] = true
		_, err = tx.ExecContext(ctx, "insert into re_cxtab_dimension values(?,?,?,?,?,'Y')", d.ID, d.Description, d.Position, d.HideHTML, d.Order)
		if err != nil {
			return err
		}
	}
	factSlots := make([]int, 0, len(cube.Facts))
	for _, f := range cube.Facts {
		key := f.ValueName
		for suffix := 0; key == "" || names[strings.ToUpper(key)]; suffix++ {
			key = fmt.Sprintf("M%d", f.ID)
			if suffix > 0 {
				key += fmt.Sprintf("_%d", suffix)
			}
		}
		names[strings.ToUpper(key)] = true
		cols = append(cols, key)
		slot := -1
		for i, id := range cube.ValueColumns {
			if f.UserFact == "" && f.ColumnID == id {
				slot = len(cube.Dimensions) + i
				break
			}
		}
		factSlots = append(factSlots, slot)
		fn := f.Function
		if fn == "" {
			fn = "SUM"
		}
		_, err = tx.ExecContext(ctx, "insert into re_cxtab_fact values(?,?,?,?,?,?,?,?,'Y')",
			f.ID, f.Description, fn, cubeOptional(f.UserFact), cubeOptional(f.ValueName), cubeOptional(f.Format), f.Grade, f.Order)
		if err != nil {
			return err
		}
	}
	for i, col := range cols {
		cols[i] = `"` + strings.ReplaceAll(col, `"`, `""`) + `"`
	}
	list := strings.Join(cols, ",")
	if _, err = tx.ExecContext(ctx, "create table ad_cxtab_data("+list+")"); err != nil {
		return err
	}
	placeholders := strings.Repeat("?,", len(cols)-1) + "?"
	stmt, err := tx.PrepareContext(ctx, "insert into ad_cxtab_data values("+placeholders+")")
	if err != nil {
		return err
	}
	defer stmt.Close()
	if err = writeCubeRows(ctx, stmt, cube, factSlots, next); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "insert into ad_cxtab values(?,?,?,?,?,?,?,?)",
		info.RunID, cube.Name, info.Filter, info.Owner, info.Created.Format("2006/01/02 15:04:05"), cube.SourceRows, info.Grade,
		"select "+list+" from ad_cxtab_data")
	if err != nil {
		return err
	}
	if info.ServerURL != "" {
		if _, err = tx.ExecContext(ctx, "insert into ad_cxtab_param values('serverurl','服务器地址',?)", info.ServerURL); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func writeCubeRows(ctx context.Context, stmt *sql.Stmt, cube *Cube, factSlots []int, next func() ([]*string, error)) error {
	var data bytes.Buffer
	data.WriteByte('[')
	n := len(cube.Dimensions)
	values := make([]any, n+len(cube.Facts))
	for {
		row, err := next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		encoded, err := json.Marshal(row)
		if err != nil {
			return err
		}
		if data.Len()+len(encoded)+2 > cubeDataMax {
			return ErrCubeSize
		}
		if cube.SourceRows > 0 {
			data.WriteByte(',')
		}
		data.Write(encoded)
		clear(values)
		for i, value := range row[:n] {
			values[i] = ""
			if value != nil {
				values[i] = *value
			}
		}
		for i, slot := range factSlots {
			if slot >= 0 && row[slot] != nil {
				value, err := strconv.ParseFloat(*row[slot], 64)
				if err != nil {
					return fmt.Errorf("convert cube measure: %w", err)
				}
				values[n+i] = value
			}
		}
		if _, err = stmt.ExecContext(ctx, values...); err != nil {
			return err
		}
		cube.SourceRows++
	}
	data.WriteByte(']')
	cube.Rows = data.Bytes()
	return nil
}

func cubeOptional(text string) any {
	if text == "" {
		return nil
	}
	return text
}
