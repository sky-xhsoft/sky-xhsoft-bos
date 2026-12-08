package meta

import "strings"

// RetiredTable reserves retired table IDs and names, including inactive drafts.
func RetiredTable(id int64, name string) bool {
	return id == 22887 || strings.EqualFold(name, "ad_sysmodel") || id == 1000001 || id == 1000002 || strings.EqualFold(name, "t_bosqa1114ad98") ||
		strings.EqualFold(name, "v_bosqa1114ad98") || id == 130020 || strings.EqualFold(name, "d_demo_document") || strings.EqualFold(name, "d_demo_posting") ||
		id == 150006 || id == 150010 || strings.EqualFold(name, "t_month") || strings.EqualFold(name, "t_day") ||
		id == 171000 || id == 171200 || id == 172010 || id == 15275 || id == 15280 || id == 21741 ||
		strings.EqualFold(name, "c_begiinning") || strings.EqualFold(name, "c_begiinningitem") ||
		strings.EqualFold(name, "c_begiinning_storyitem") ||
		strings.EqualFold(name, "bb_tree_node") || strings.EqualFold(name, "bb_tree_east")
}
