package app

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestFileMetadataAndPreview(t *testing.T) {
	c := newAPITest(t)
	name := fmt.Sprintf("BC file %d", time.Now().UnixNano())
	report := c.create("re_report", map[string]any{
		"name": name, "sys_table_id": "10010", "reporttype": "O",
	})
	template := c.create(reportTemplate, map[string]any{
		"name": name, "sys_table_id": "10010", "reporttype": "L",
		"re_cxtab_category_id": c.create(reportCategory, map[string]any{"name": name}), "sys_processqueue_id": 120250,
	})
	legacyID := int64(870001)
	execSQL(t, c, "insert into xhsky_legacy.bc_template_migration(legacy_id,template_id) values($1,$2)", legacyID, template)
	t.Cleanup(func() { execSQL(t, c, "delete from xhsky_legacy.bc_template_migration where legacy_id=$1", legacyID) })

	metadata := func(path string) *printFileMetadata {
		t.Helper()
		var result struct {
			File *printFileMetadata `json:"file"`
		}
		c.json("GET", path+"?view=metadata", nil, 200, &result)
		return result.File
	}

	for _, path := range []string{"/bc/reports/" + report + "/file", "/bc/templates/" + template + "/file"} {
		if got := metadata(path); got != nil {
			t.Fatalf("expected no file, got %+v", got)
		}
		c.json("GET", path+"?view=preview", nil, 422, nil)
		c.json("PUT", path, map[string]string{"filename": "报价.jrxml", "content": printTestXML}, 200, nil)
		got := metadata(path)
		if got == nil || got.Filename != "报价.jrxml" || got.SizeBytes != len(printTestXML) || got.ModifiedAt.IsZero() {
			t.Fatalf("incorrect metadata for %s: %+v", path, got)
		}
		var preview struct{ Content string }
		c.json("GET", path+"?view=preview", nil, 200, &preview)
		if preview.Content != printTestXML {
			t.Fatalf("incorrect preview for %s: %s", path, preview.Content)
		}
	}
	legacy := fmt.Sprintf("/bc/cxtabs/%d/file", legacyID)
	if got := metadata(legacy); got == nil || got.Filename != "报价.jrxml" {
		t.Fatalf("legacy must resolve to the migrated attachment, got %+v", got)
	}

	ctx := context.Background()
	var permission []byte
	err := c.db.QueryRow(ctx, "select coalesce(jsonb_agg(to_jsonb(p)), '[]') from b_groupperm p where group_id=1 and sys_directory_id=170911").Scan(&permission)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "delete from b_groupperm where group_id=1 and sys_directory_id=170911")
		execSQL(t, c, "insert into b_groupperm select * from jsonb_populate_recordset(null::b_groupperm,$1)", permission)
	})
	execSQL(t, c, `insert into b_groupperm(group_id,sys_directory_id,permission) values(1,170911,0)
		on conflict(group_id,sys_directory_id) do update set permission=0`)
	for _, path := range []string{"/bc/templates/" + template + "/file", legacy} {
		c.json("GET", path+"?view=metadata", nil, 403, nil)
		c.json("GET", path+"?view=preview", nil, 403, nil)
	}

	execSQL(t, c, "update re_report set sys_client_id=2 where id=$1", report)
	t.Cleanup(func() { execSQL(t, c, "update re_report set sys_client_id=1 where id=$1", report) })
	c.json("GET", "/bc/reports/"+report+"/file?view=metadata", nil, 403, nil)
	c.json("GET", "/bc/reports/"+report+"/file?view=preview", nil, 403, nil)
}
