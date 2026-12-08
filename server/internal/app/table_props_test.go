package app

import (
	"context"
	"testing"
)

// SYS_TABLE.PROPS：orderby 取代 ORDERNO 缺省排序；allow_embed_edit=false 关闭内嵌编辑；isFold 折叠。
func TestTablePropsDriveModel(t *testing.T) {
	c := newAPITest(t)
	var param struct {
		Layouts []struct {
			ID     int64 `json:"id"`
			Orders []struct {
				C string `json:"c"`
				T bool   `json:"t"`
			} `json:"orders"`
		} `json:"layouts"`
	}
	c.json("GET", "/meta/sys_param", nil, 200, &param)
	found := false
	for _, l := range param.Layouts {
		if l.ID == 0 {
			found = true
			if len(l.Orders) != 1 || l.Orders[0].C != "SYS_PARAM.ORDER_NO" || !l.Orders[0].T {
				t.Fatalf("orderby not applied: %+v", l.Orders)
			}
		}
	}
	if !found {
		t.Fatal("no standard view")
	}
	c.json("GET", "/data/sys_param?page_size=5", nil, 200, nil)
	var item struct {
		EmbeddedEdit *bool `json:"embedded_edit"`
	}
	var originalProps *string
	if err := c.db.QueryRow(context.Background(), "select props from sys_table where lower(name)='crm_quote_line'").Scan(&originalProps); err != nil {
		t.Fatal(err)
	}
	if _, err := c.db.Exec(context.Background(), `update sys_table set props='{"allow_embed_edit":false}' where lower(name)='crm_quote_line'`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := c.db.Exec(context.Background(), `update sys_table set props=$1 where lower(name)='crm_quote_line'`, originalProps); err != nil {
			t.Error(err)
		}
	})
	c.json("GET", "/meta/crm_quote_line", nil, 200, &item)
	if item.EmbeddedEdit == nil || *item.EmbeddedEdit {
		t.Fatal("allow_embed_edit=false not applied")
	}
	c.json("GET", "/data/crm_quote_line?page_size=5", nil, 200, nil)
	var users struct {
		Fold bool `json:"fold"`
	}
	c.json("GET", "/meta/sys_users", nil, 200, &users)
	if !users.Fold {
		t.Fatal("isFold=Y not applied")
	}
}
