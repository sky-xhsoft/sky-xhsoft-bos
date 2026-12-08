//go:build ignore

// Generate server/samples/crm/demo-data.json (fictional CRM demo data).
//
//	cd server/samples/crm && go run gen_demo_data.go
//
// The output is deterministic. Every record has a stable business reference
// ("ref"); relations are written as "@<ref>" and resolved by the loader
// (demo_data_test.go) while it writes the records through the product API.
// Quote amounts follow the F1 discount/tax rule (computed in integer cents,
// rounded half up) and are stored as "expect" so the loader can compare them
// with what the server computed.
package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"strings"
	"time"
)

type M = map[string]any

type Rec struct {
	Ref    string `json:"ref"`
	Values M      `json:"values"`
	Where  M      `json:"where,omitempty"`
	Expect M      `json:"expect,omitempty"`
	// Result names the record an action creates: its ref, table, and the column
	// of the acted-on row that holds the new id.
	Result M `json:"result,omitempty"`
}

type Entry struct {
	Table   string `json:"table"`
	Op      string `json:"op"`
	Action  string `json:"action,omitempty"`
	Records []Rec  `json:"records"`
}

var (
	entries []Entry
	rng     = rand.New(rand.NewSource(2611))
	today   = time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)
)

func table(name string, recs []Rec, op ...string) {
	o := "create"
	if len(op) > 0 {
		o = op[0]
	}
	entries = append(entries, Entry{Table: name, Op: o, Records: recs})
}

// transition fires a state-model edge by code (POST /api/data/{table}/{id}/transitions).
func transition(name, code string, refs []string) {
	var recs []Rec
	for _, r := range refs {
		recs = append(recs, Rec{Ref: r, Values: M{"code": code}})
	}
	entries = append(entries, Entry{Table: name, Op: "transition", Records: recs})
}

// submit calls the generic submit entry (POST /api/data/{table}/{id}/submit).
func submit(name string, refs []string) {
	var recs []Rec
	for _, r := range refs {
		recs = append(recs, Rec{Ref: r, Values: M{}})
	}
	entries = append(entries, Entry{Table: name, Op: "submit", Records: recs})
}

// action runs a managed action (sys_action.name) on each record; "values" are
// the action's input parameters.
func action(name, act string, recs []Rec) {
	entries = append(entries, Entry{Table: name, Op: "action", Action: act, Records: recs})
}

func d(off int) string { return today.AddDate(0, 0, off).Format("2006-01-02") }
func ts(off, hour int) string {
	return fmt.Sprintf("%sT%02d:00:00+08:00", d(off), hour)
}
func money(c int64) string { return fmt.Sprintf("%d.%02d", c/100, c%100) }
func ref(s string) string  { return "@" + s }
func pick[T any](xs []T, i int) T {
	return xs[i%len(xs)]
}
func opt(cond bool, v any) any {
	if cond {
		return v
	}
	return nil
}

func main() {
	// ------------------------------------------------------------ users
	mgrs := [][2]string{{"demomgr1", "周明远"}, {"demomgr2", "林海波"}, {"demomgr3", "赵岚"}}
	sals := [][2]string{{"demosales1", "陈思雨"}, {"demosales2", "刘子轩"}, {"demosales3", "黄嘉怡"},
		{"demosales4", "吴天佑"}, {"demosales5", "郑雅文"}, {"demosales6", "孙浩然"}}
	var users []Rec
	for i, u := range append(append([][2]string{}, mgrs...), sals...) {
		users = append(users, Rec{Ref: fmt.Sprintf("USR-DEMO-%02d", i+1),
			Values: M{"name": u[0], "truename": u[1], "email": u[0] + "@example.test"}})
	}
	table("sys_users", users)
	table("sys_users", []Rec{{Ref: "USR-ADMIN", Values: M{}, Where: M{"name": "admin"}}}, "existing")
	// Example groups created by configuration.hurl. The administrator joins the
	// supervisor group so that supervisor-only edges (invoice issue) can run.
	var members []Rec
	for i := range users {
		g := "CRM 销售"
		if i < 3 {
			g = "CRM 主管"
		}
		members = append(members, Rec{Ref: users[i].Ref, Values: M{"group": g}})
	}
	members = append(members, Rec{Ref: "USR-ADMIN", Values: M{"group": "CRM 主管"}})
	entries = append(entries, Entry{Table: "sys_users", Op: "membership", Records: members})
	MGR := []string{ref("USR-DEMO-01"), ref("USR-DEMO-02"), ref("USR-DEMO-03")}
	var SAL []string
	for i := 4; i <= 9; i++ {
		SAL = append(SAL, ref(fmt.Sprintf("USR-DEMO-%02d", i)))
	}

	// ------------------------------------------------------------ stages (existing)
	stages := []string{"CONTACT", "NEEDS", "OFFER", "NEGOTIATE", "WON", "LOST"}
	var st []Rec
	for _, c := range stages {
		st = append(st, Rec{Ref: "STG-" + c, Values: M{}, Where: M{"code": c}})
	}
	table("crm_stage", st, "existing")

	// ------------------------------------------------------------ teams
	teams := [][2]string{{"TM-EAST", "华东销售组"}, {"TM-SOUTH", "华南销售组"}, {"TM-NORTH", "华北销售组"}}
	TEAM := []string{ref("TM-EAST"), ref("TM-SOUTH"), ref("TM-NORTH")}
	var tr, mr, pr []Rec
	for i, t := range teams {
		tr = append(tr, Rec{Ref: t[0], Values: M{"code": t[0], "name": t[1], "manager_id": MGR[i], "notes": "虚构演示团队"}})
		for j, u := range []string{MGR[i], SAL[2*i], SAL[2*i+1]} {
			note := "销售代表"
			if j == 0 {
				note = "主管"
			}
			mr = append(mr, Rec{Ref: fmt.Sprintf("TMB-%d%d", i+1, j+1), Values: M{"team_id": TEAM[i], "member_id": u, "notes": note}})
		}
		pr = append(pr, Rec{Ref: fmt.Sprintf("PR-%d", i+1), Values: M{"name": t[1] + "公海规则", "team_id": TEAM[i],
			"idle_days": 30 + 15*i, "no_deal_days": 90 + 30*i, "claim_cap": 40 + 10*i, "notes": "虚构规则，仅用于演示"}})
	}
	table("crm_team", tr)
	table("crm_team_member", mr)
	table("crm_pool_rule", pr)
	// Teams point forward to their pool rule (used by the pool-recycle time rule offset).
	var tp []Rec
	for i, t := range teams {
		tp = append(tp, Rec{Ref: t[0], Values: M{"pool_rule_id": ref(fmt.Sprintf("PR-%d", i+1))}})
	}
	table("crm_team", tp, "patch")

	// ------------------------------------------------------------ campaigns
	type camp struct {
		n, k       string
		b, c       int
		start, end int
	}
	camps := []camp{{"春季智能制造展", "EXPO", 80000, 76500, -190, -186}, {"线上数字化转型研讨会", "WEBINAR", 20000, 18200, -150, -150},
		{"老客户转介绍季", "PROMOTION", 30000, 21800, -120, -30}, {"行业白皮书推广", "PROMOTION", 45000, 39600, -100, -40},
		{"秋季工业博览会", "EXPO", 120000, 98000, -60, -55}, {"年终客户答谢会", "OTHER", 50000, 12000, 10, 12}}
	var cr []Rec
	var CAMP []string
	for i, c := range camps {
		r := fmt.Sprintf("CMP-%02d", i+1)
		CAMP = append(CAMP, ref(r))
		cr = append(cr, Rec{Ref: r, Values: M{"name": c.n, "kind": c.k, "budget": c.b, "actual_cost": c.c,
			"start_on": d(c.start), "end_on": d(c.end), "assignee_id": SAL[i%6]}})
	}
	table("crm_campaign", cr)

	// ------------------------------------------------------------ product categories and products
	type cat struct{ code, name, parent, summary string }
	cats := []cat{{"SOFT", "软件", "", "Y"}, {"HARD", "硬件", "", "Y"}, {"SERV", "服务", "", "Y"},
		{"PLAT", "平台软件", "SOFT", "N"}, {"APP", "行业应用", "SOFT", "N"}, {"TERM", "终端设备", "HARD", "N"},
		{"SENS", "传感配件", "HARD", "N"}, {"IMPL", "实施与培训", "SERV", "N"}, {"MAIN", "维保与咨询", "SERV", "N"}}
	var ctr []Rec
	for i, c := range cats {
		ctr = append(ctr, Rec{Ref: "CAT-" + c.code, Values: M{"code": "PC-" + c.code, "name": c.name,
			"parent_id": opt(c.parent != "", ref("CAT-"+c.parent)), "summary_flag": c.summary, "sort_no": 10 * (i + 1)}})
	}
	table("crm_product_category", ctr)
	type prod struct {
		code, name, cat, unit string
		price, cost           int64
	}
	prods := []prod{{"P-PLAT-STD", "星舟业务平台 标准版", "PLAT", "YEAR", 36000, 21600}, {"P-PLAT-PRO", "星舟业务平台 专业版", "PLAT", "YEAR", 58000, 34800},
		{"P-MOD-CRM", "客户关系扩展模块", "PLAT", "SET", 12000, 7200}, {"P-MOD-RPT", "报表分析模块", "PLAT", "SET", 9800, 5900},
		{"P-APP-MFG", "制造行业应用包", "APP", "SET", 42000, 25200}, {"P-HW-TERM", "手持采集终端", "TERM", "EACH", 2680, 1700},
		{"P-HW-GATE", "数据网关", "TERM", "EACH", 4500, 2900}, {"P-HW-SENS", "传感器套件", "SENS", "SET", 1980, 1200},
		{"P-HW-LBL", "标签打印机（旧款）", "SENS", "EACH", 1280, 800}, {"P-HW-CABL", "布线套件", "SENS", "SET", 860, 520},
		{"P-SV-IMPL", "实施服务", "IMPL", "HOUR", 800, 500}, {"P-SV-TRN", "培训服务", "IMPL", "HOUR", 600, 380},
		{"P-SV-INST", "上门安装", "IMPL", "EACH", 1500, 900}, {"P-SV-SUP", "年度维保", "MAIN", "YEAR", 18000, 10800},
		{"P-SV-CONS", "业务咨询", "MAIN", "HOUR", 1200, 700}}
	var pdr []Rec
	price := map[string]int64{}
	unit := map[string]string{}
	var onsale []string
	for _, p := range prods {
		state := "ON"
		if p.code == "P-HW-LBL" {
			state = "OFF"
		} else {
			onsale = append(onsale, p.code)
		}
		price[p.code] = p.price * 100
		unit[p.code] = p.unit
		pdr = append(pdr, Rec{Ref: p.code, Values: M{"code": p.code, "name": p.name, "category_id": ref("CAT-" + p.cat), "unit": p.unit,
			"standard_price": p.price, "cost_price": p.cost, "specification": "虚构产品，规格以演示为准", "product_state": state}})
	}
	table("crm_product", pdr)

	// ------------------------------------------------------------ accounts
	names := []string{"星河智造科技", "云岭精密机械", "海辰食品加工", "远帆物流供应链", "北辰新能源装备", "金穗农业科技",
		"明湖医疗器械", "青禾包装材料", "鼎盛汽车配件", "百川纺织", "晨曦教育科技", "瑞丰电子元件",
		"长风建材", "银杏连锁零售", "启航软件服务", "磐石重工", "锦绣家居", "蓝港贸易", "天工自动化",
		"华裕化工", "朗润环保科技", "宏图印刷"}
	type account struct{ num, name, parent, summary string }
	accs := []account{{"CUS-202611-00001", "星舟演示集团", "", "Y"}, {"CUS-202611-00002", "远洋演示控股", "", "Y"}}
	for i, n := range names {
		parent := ""
		if i < 4 {
			parent = accs[0].num
		} else if i < 7 {
			parent = accs[1].num
		}
		accs = append(accs, account{fmt.Sprintf("CUS-202611-%05d", i+3), n + "有限公司", parent, "N"})
	}
	industries := []string{"TECH", "MFG", "RETAIL", "SERVICE", "OTHER"}
	sources := []string{"CAMPAIGN", "REFERRAL", "INBOUND", "OUTBOUND", "OTHER"}
	teamOf := map[string]int{}
	owner := map[string]any{}
	accName := map[string]string{}
	var ar []Rec
	var allAcc, owned []string
	for i, a := range accs {
		t := i % 3
		var own any
		if i < 20 {
			own = SAL[2*t+(i/3)%2]
			if i >= 2 {
				owned = append(owned, a.num)
			}
		}
		teamOf[a.num] = t
		owner[a.num] = own
		accName[a.num] = a.name
		allAcc = append(allAcc, a.num)
		ar = append(ar, Rec{Ref: a.num, Values: M{"name": a.name, "short_name": string([]rune(a.name)[:4]),
			"parent_id": opt(a.parent != "", ref(a.parent)), "summary_flag": a.summary, "industry": pick(industries, i),
			"grade": string("ABCD"[(i*7)%4]), "source": pick(sources, i), "campaign_id": opt(i%5 == 0, CAMP[i%6]),
			"team_id": TEAM[t], "phone": fmt.Sprintf("021-5550%04d", 1000+i),
			"email": fmt.Sprintf("info%02d@example.test", i+1), "website": fmt.Sprintf("https://www.example.test/c%02d", i+1),
			"address": fmt.Sprintf("虚构路 %d 号（演示地址）", 100+i), "annual_revenue": 5000000 * (1 + i%9),
			"employee_count": 50 * (1 + i%12), "notes": "虚构客户，仅用于演示"}})
	}
	table("crm_account", ar)
	// Owners are not writable on create (they default to the current user and
	// change only through assignment), so assign and release by action.
	var assign, release []Rec
	for i, a := range accs {
		if own := owner[a.num]; own != nil {
			assign = append(assign, Rec{Ref: a.num, Values: M{"recipient": own}})
		} else {
			release = append(release, Rec{Ref: a.num, Values: M{}})
		}
		_ = i
	}
	action("crm_account", "CRM_ASSIGN", assign)
	action("crm_account", "CRM_RELEASE", release)
	ownerOf := func(a string) any {
		if o := owner[a]; o != nil {
			return o
		}
		return SAL[2*teamOf[a]]
	}

	// ------------------------------------------------------------ contacts and preferences
	surn := []rune("王李张刘陈杨黄赵周吴徐孙马朱胡郭何高林罗")
	given := []string{"伟", "芳", "娜", "敏", "静", "磊", "洋", "艳", "勇", "杰", "娟", "涛", "明", "超", "秀英", "霞", "平", "刚",
		"桂英", "玲", "鹏", "辉", "华", "宇", "琳", "宁", "凯", "倩", "斌", "颖", "璐", "航", "欣", "浩", "萱",
		"俊", "婷", "帆", "琪", "睿", "彤", "晨", "阳", "楠", "岩", "雪", "雯", "博"}
	titles := []string{"总经理", "采购经理", "信息部经理", "财务总监", "运营总监", "生产主管", "IT 主管", "副总经理"}
	contactOf := map[string][]string{}
	var cor, prr []Rec
	channels := []string{"CALL", "EMAIL", "WECHAT", "MEETING", "VISIT"}
	for i, a := range allAcc {
		for j := 0; j < 2; j++ {
			k := 2*i + j
			r := fmt.Sprintf("CTC-202611-%05d", k+1)
			flag := "N"
			if j == 0 {
				flag = "Y"
			}
			cor = append(cor, Rec{Ref: r, Values: M{"name": string(surn[k%len(surn)]) + given[k%len(given)], "account_id": ref(a),
				"job_title": pick(titles, k*3), "mobile": fmt.Sprintf("1380001%04d", k+1), "email": fmt.Sprintf("contact%02d@example.test", k+1),
				"wechat": fmt.Sprintf("demo_wx_%03d", k+1), "primary_flag": flag, "birthday": d(-365*(28+k%20) - k*3), "notes": "虚构联系人"}})
			contactOf[a] = append(contactOf[a], r)
		}
		c := contactOf[a][0]
		quiet := [][2]string{{"21:00", "08:00"}, {"22:30", "07:30"}}[i%2]
		prr = append(prr, Rec{Ref: "PREF-" + c[4:], Values: M{"contact_id": ref(c), "channel": pick(channels, i),
			"quiet_from": quiet[0], "quiet_to": quiet[1], "notes": "演示沟通偏好"}})
	}
	table("crm_contact", cor)
	table("crm_contact_pref", prr)

	// ------------------------------------------------------------ leads
	coNames := []string{"汇智", "凌云", "沃野", "拓海", "盛景", "安途", "博远", "卓越", "恒信", "嘉禾", "易通", "天启", "太和",
		"清源", "同舟", "鸿运", "德润", "万里", "新锐", "立达", "元启", "岚山", "瑞祥", "泰岳", "旭日", "和美",
		"乾元", "致远", "盈科", "朗悦", "崇文", "海纳"}
	var lr []Rec
	var LEADS, leadState []string
	for i, c := range coNames {
		r := fmt.Sprintf("LEAD-202611-%05d", i+1)
		LEADS = append(LEADS, r)
		state := "NEW"
		if i >= 12 && i < 24 {
			state = "WORKING"
		} else if i >= 24 && i < 28 {
			state = "INVALID"
		}
		t := i % 3
		lr = append(lr, Rec{Ref: r, Values: M{"company_name": c + pick([]string{"科技", "制造", "商贸", "实业"}, i) + "有限公司",
			"contact_name": string(surn[(i*5)%len(surn)]) + given[(i*7)%len(given)], "mobile": fmt.Sprintf("1390002%04d", i+1),
			"email": fmt.Sprintf("lead%02d@example.test", i+1), "source": pick(sources, i), "campaign_id": opt(i%5 == 0, CAMP[i%6]),
			"team_id": TEAM[t], "next_follow_at": ts(1+i%14, 10)}})
		leadState = append(leadState, state)
	}
	table("crm_lead", lr)
	// lead_state changes only through actions: start following up, invalidate, convert.
	var start, invalid, convert []Rec
	for i, s := range leadState {
		switch {
		case s == "WORKING":
			start = append(start, Rec{Ref: LEADS[i], Values: M{}})
		case s == "INVALID":
			invalid = append(invalid, Rec{Ref: LEADS[i], Values: M{}})
		}
	}
	for i := 12; i < 16; i++ { // four working leads are converted into existing accounts
		convert = append(convert, Rec{Ref: LEADS[i], Values: M{"account": ref(owned[3+i-12])}})
	}
	action("crm_lead", "CRM_START_LEAD", start)
	action("crm_lead", "CRM_INVALIDATE_LEAD", invalid)
	action("crm_lead", "CRM_CONVERT", convert)

	// ------------------------------------------------------------ opportunities
	var plan []string
	for _, p := range []struct {
		s string
		n int
	}{{"CONTACT", 8}, {"NEEDS", 8}, {"OFFER", 8}, {"NEGOTIATE", 6}, {"WON", 7}, {"LOST", 5}} {
		for i := 0; i < p.n; i++ {
			plan = append(plan, p.s)
		}
	}
	lostFrom := []string{"NEEDS", "OFFER", "OFFER", "NEGOTIATE", "NEGOTIATE"}
	reasons := []string{"PRICE", "COMPETITOR", "NO_BUDGET", "DEFERRED", "COMPETITOR"}
	notes := []string{"客户预算低于报价，未接受折让", "对方以更低价格和现成方案中标", "本年度预算已冻结", "项目整体搁置至下一年度", "对方已有同类系统，客户选择续用"}
	topics := []string{"智能工厂升级", "业务平台采购", "设备联网改造", "数据看板建设", "销售协同系统", "年度维保续签",
		"产线数字化", "仓储自动化", "客户关系管理上线", "报表分析平台"}
	expOff := map[string]int{"CONTACT": 120, "NEEDS": 90, "OFFER": 60, "NEGOTIATE": 30, "WON": -20, "LOST": -15}
	oppAcc := map[string]string{}
	var orr []Rec
	var OPP, finalOpen []string
	lostN := 0
	for i, s := range plan {
		r := fmt.Sprintf("OPP-202611-%05d", i+1)
		a := pick(owned, i)
		oppAcc[r] = a
		OPP = append(OPP, r)
		v := M{"name": string([]rune(accName[a])[:4]) + " " + pick(topics, i) + "项目", "account_id": ref(a),
			"expected_on": d(expOff[s] + (i%7)*4), "assignee_id": ownerOf(a), "team_id": TEAM[teamOf[a]]}
		if s == "CONTACT" || s == "NEEDS" {
			v["manual_amount"] = 30000 + 15000*(i%8)
		}
		orr = append(orr, Rec{Ref: r, Values: v})
		switch s {
		case "WON":
			finalOpen = append(finalOpen, "NEGOTIATE")
		case "LOST":
			finalOpen = append(finalOpen, lostFrom[lostN])
			lostN++
		default:
			finalOpen = append(finalOpen, s)
		}
	}
	table("crm_opportunity", orr)

	// ------------------------------------------------------------ quotes
	type qspec struct{ opp, acc, state string }
	by := map[string][]string{
		"OFFER":     {"DRAFT", "DRAFT", "DRAFT", "APPROVED", "APPROVED", "SENT", "SENT", "SENT"},
		"NEGOTIATE": {"SENT", "SENT", "SENT", "SENT", "APPROVED", "APPROVED"},
		"WON":       {"ACCEPTED", "ACCEPTED", "ACCEPTED", "ACCEPTED", "ACCEPTED", "ACCEPTED", "ACCEPTED"},
		"LOST":      {"REJECTED", "REJECTED", "REJECTED", "SENT", "SENT"}}
	cnt := map[string]int{}
	var specs []qspec
	for i, s := range plan {
		if l, ok := by[s]; ok {
			specs = append(specs, qspec{OPP[i], oppAcc[OPP[i]], l[cnt[s]]})
			cnt[s]++
		}
	}
	specs = append(specs, qspec{"", owned[2], "ACCEPTED"}, qspec{"", owned[9], "ACCEPTED"},
		qspec{"", owned[14], "DRAFT"}, qspec{"", owned[16], "DRAFT"})
	bigDraft := len(specs) - 2 // above the approval threshold, still a draft
	var qr, lnr []Rec
	qTotal := map[string]int64{}
	qState := map[string]string{}
	qAcc := map[string]string{}
	var qSubmit, qSend, qAccept, qReject []string
	for i, sp := range specs {
		r := fmt.Sprintf("QUO-202611-%05d", i+1)
		type line struct {
			code   string
			qty    int64
			disc   int64
			amount int64
		}
		var ls []line
		var sub, da, ta, total, hd, tax int64
		var maxd float64
		for try := 0; ; try++ {
			if try > 2000 {
				panic("no quote lines")
			}
			ls = ls[:0]
			n := []int{2, 3, 3, 4}[rng.Intn(4)]
			perm := rng.Perm(len(onsale))[:n]
			sub = 0
			for _, pi := range perm {
				c := onsale[pi]
				var qty int64
				switch unit[c] {
				case "HOUR":
					qty = []int64{20, 40, 60, 80}[rng.Intn(4)]
				case "YEAR":
					qty = []int64{1, 1, 2}[rng.Intn(3)]
				default:
					qty = []int64{1, 1, 2, 5, 10}[rng.Intn(5)]
				}
				dp := []int64{0, 0, 5, 10}[rng.Intn(4)]
				amt := (price[c]*qty*(100-dp) + 50) / 100
				ls = append(ls, line{c, qty, dp, amt})
				sub += amt
			}
			hd = []int64{0, 3, 5, 8}[rng.Intn(4)]
			tax = []int64{6, 6, 13}[rng.Intn(3)]
			da = (sub*hd + 50) / 100
			ta = ((sub-da)*tax + 50) / 100
			total = sub - da + ta
			maxd = 0
			for _, l := range ls {
				m := 100 * (1 - (1-float64(l.disc)/100)*(1-float64(hd)/100))
				if m > maxd {
					maxd = m
				}
			}
			if i == bigDraft {
				if total > 10000000 {
					break
				}
			} else if total >= 2000000 && total <= 9500000 && maxd <= 20 {
				break
			}
		}
		qTotal[r], qState[r], qAcc[r] = total, sp.state, sp.acc
		qr = append(qr, Rec{Ref: r, Values: M{"account_id": ref(sp.acc), "opportunity_id": opt(sp.opp != "", ref(sp.opp)),
			"contact_id": ref(contactOf[sp.acc][0]), "assignee_id": ownerOf(sp.acc),
			"valid_until": d(50+i%40) + "T23:59:59Z", "discount_pct": hd, "tax_pct": tax},
			Expect: M{"subtotal": money(sub), "discount_amount": money(da), "tax_amount": money(ta), "total_amount": money(total),
				"quote_state": sp.state}})
		for n, l := range ls {
			lnr = append(lnr, Rec{Ref: fmt.Sprintf("%s-L%d", r, (n+1)*10), Values: M{"quote_id": ref(r), "line_no": (n + 1) * 10,
				"product_id": ref(l.code), "quantity": l.qty, "discount_pct": l.disc},
				Expect: M{"unit_price": money(price[l.code]), "line_amount": money(l.amount)}})
		}
		switch sp.state {
		case "APPROVED":
			qSubmit = append(qSubmit, r)
		case "SENT":
			qSubmit = append(qSubmit, r)
			qSend = append(qSend, r)
		case "ACCEPTED":
			qSubmit, qSend, qAccept = append(qSubmit, r), append(qSend, r), append(qAccept, r)
		case "REJECTED":
			qSubmit, qSend, qReject = append(qSubmit, r), append(qSend, r), append(qReject, r)
		}
	}
	table("crm_quote", qr)
	table("crm_quote_line", lnr)
	// The stage is a state field: move it one stage at a time with the "advance" edge.
	// Entering "方案报价" requires at least one quote, so this runs after the quotes exist.
	idx := map[string]int{"CONTACT": 0, "NEEDS": 1, "OFFER": 2, "NEGOTIATE": 3}
	for step := 1; step <= 3; step++ {
		var rs []string
		for i, r := range OPP {
			if idx[finalOpen[i]] >= step {
				rs = append(rs, r)
			}
		}
		transition("crm_opportunity", "advance", rs)
	}
	// Submit applies the approval rule (no review below the thresholds), then
	// the manual edges send / accepted / rejected move the quote on.
	submit("crm_quote", qSubmit)
	transition("crm_quote", "send", qSend)
	transition("crm_quote", "accepted", qAccept)
	transition("crm_quote", "rejected", qReject)
	var wonOpp, lostRecs []string
	var lostReason []Rec
	lostN = 0
	for i, s := range plan {
		switch s {
		case "WON":
			wonOpp = append(wonOpp, OPP[i])
		case "LOST":
			lostRecs = append(lostRecs, OPP[i])
			lv := M{"loss_reason": reasons[lostN], "loss_note": notes[lostN]}
			if reasons[lostN] == "COMPETITOR" {
				lv["competitor"] = "虚构竞品" + string(rune('A'+lostN)) + "公司"
			}
			lostReason = append(lostReason, Rec{Ref: OPP[i], Values: lv})
			lostN++
		}
	}
	transition("crm_opportunity", "won", wonOpp)
	table("crm_opportunity", lostReason, "patch")
	transition("crm_opportunity", "lost", lostRecs)

	// ------------------------------------------------------------ contracts, plans, payments, invoices
	var accepted []string
	for _, sp := range specs {
		_ = sp
	}
	for i := range specs {
		r := fmt.Sprintf("QUO-202611-%05d", i+1)
		if qState[r] == "ACCEPTED" {
			accepted = append(accepted, r)
		}
	}
	type con struct {
		acc    string
		amount int64
		signed int
	}
	cons := map[string]con{}
	var conOrder []string
	var cq, cr2, plr, pyr, ivr []Rec
	var ivIssue []Rec
	var ivIssued []string
	payN, invN := 0, 0
	for i := 0; i < 12; i++ {
		r := fmt.Sprintf("CON-202611-%05d", i+1)
		var q string
		var a string
		var amount int64
		if i < len(accepted) {
			q = accepted[i]
			a = qAcc[q]
			amount = qTotal[q]
		} else {
			a = pick(owned, i*3+1)
			amount = []int64{4800000, 6600000, 8500000, 12000000}[i%4]
		}
		signed := -(170 - i*13)
		cons[r] = con{a, amount, signed}
		conOrder = append(conOrder, r)
		cname := string([]rune(accName[a])[:6]) + " 软件与服务合同"
		if q != "" {
			// quote_id is written only by the "generate contract" action: each accepted
			// quote produces its contract (amount = quote total, account and team from
			// the quote / account), and the quote remembers it in generated_contract_id.
			cq = append(cq, Rec{Ref: q, Values: M{"name": cname, "signed": d(signed), "start": d(signed + 7), "end": d(signed + 7 + 365)},
				Result: M{"ref": r, "table": "crm_contract", "column": "generated_contract_id"},
				Expect: M{"quote_id": ref(q), "account_id": ref(a), "amount": money(amount), "name": cname}})
		} else {
			cr2 = append(cr2, Rec{Ref: r, Values: M{"name": cname, "account_id": ref(a), "assignee_id": ownerOf(a),
				"team_id": TEAM[teamOf[a]], "signed_on": d(signed), "start_on": d(signed + 7), "end_on": d(signed + 7 + 365),
				"amount": money(amount), "renew_days": 30}})
		}
		shares := []int64{30, 40, 30}
		if i%2 == 1 {
			shares = []int64{50, 50}
		}
		var parts []int64
		var acc int64
		for k, s := range shares {
			if k == len(shares)-1 {
				parts = append(parts, amount-acc)
			} else {
				p := (amount*s + 50) / 100
				parts = append(parts, p)
				acc += p
			}
		}
		for k, amt := range parts {
			due := signed + 30 + 60*k
			pref := fmt.Sprintf("%s-P%d", r, k+1)
			plr = append(plr, Rec{Ref: pref, Values: M{"contract_id": ref(r), "installment_no": k + 1, "due_on": d(due),
				"planned_amount": money(amt), "remind_days": 7, "notes": fmt.Sprintf("第 %d 期", k+1)}})
			if due < 0 && !((i == 3 || i == 7) && k == len(parts)-1) {
				payN++
				paid := amt
				if (i+k+1)%5 == 0 {
					paid = (amt*60 + 50) / 100
				}
				recv := due + 3
				if recv > -1 {
					recv = -1
				}
				pyr = append(pyr, Rec{Ref: fmt.Sprintf("PAY-202611-%05d", payN), Values: M{"contract_id": ref(r), "plan_id": ref(pref),
					"received_on": d(recv), "amount": money(paid), "method": pick([]string{"BANK", "BANK", "CARD", "OTHER"}, payN),
					"notes": fmt.Sprintf("第 %d 期回款", k+1)}})
			}
		}
		if i%3 != 2 {
			invN++
			ir := fmt.Sprintf("INV-202611-%05d", invN)
			ivr = append(ivr, Rec{Ref: ir, Values: M{"contract_id": ref(r), "title": accName[a],
				"tax_no": fmt.Sprintf("91310000DEMO%06d", invN), "amount": money(parts[0])}})
			if invN%4 != 0 {
				ivIssue = append(ivIssue, Rec{Ref: ir, Values: M{
					"invoice_no": fmt.Sprintf("DEMO-%08d", invN), "issued_on": d(-20 + invN)}})
				ivIssued = append(ivIssued, ir)
			}
		}
	}
	action("crm_quote", "CRM_MAKE_CONTRACT", cq)
	table("crm_contract", cr2)
	table("crm_payment_plan", plr)
	table("crm_payment", pyr)
	table("crm_invoice", ivr)
	table("crm_invoice", ivIssue, "patch")
	transition("crm_invoice", "issue", ivIssued)
	var won, lose []Rec
	seenWon := map[string]bool{}
	for _, r := range conOrder {
		if a := cons[r].acc; !seenWon[a] {
			seenWon[a] = true
			won = append(won, Rec{Ref: a, Values: M{}})
		}
	}
	for _, a := range allAcc[20:22] {
		lose = append(lose, Rec{Ref: a, Values: M{}})
	}
	action("crm_account", "CRM_WON_ACCOUNT", won)
	action("crm_account", "CRM_LOSE_ACCOUNT", lose)

	// ------------------------------------------------------------ tasks and activities
	type parent struct{ col, ref string }
	var parents []parent
	for _, a := range owned {
		parents = append(parents, parent{"account_id", a})
	}
	for _, o := range OPP[:10] {
		parents = append(parents, parent{"opportunity_id", o})
	}
	for _, l := range LEADS[:6] {
		parents = append(parents, parent{"lead_id", l})
	}
	for _, a := range owned[:4] {
		parents = append(parents, parent{"contact_id", contactOf[a][1]})
	}
	teamFor := func(p parent, i int) int {
		switch p.col {
		case "account_id":
			return teamOf[p.ref]
		case "opportunity_id":
			return teamOf[oppAcc[p.ref]]
		}
		return i % 3
	}
	tstate := []string{}
	for _, p := range []struct {
		s string
		n int
	}{{"TODO", 12}, {"DOING", 6}, {"DONE", 6}, {"CANCELLED", 4}} {
		for i := 0; i < p.n; i++ {
			tstate = append(tstate, p.s)
		}
	}
	var tkr []Rec
	for i := 0; i < 28; i++ {
		p := parents[i]
		t := teamFor(p, i)
		tkr = append(tkr, Rec{Ref: fmt.Sprintf("TSK-202611-%05d", i+1), Values: M{
			"subject": pick([]string{"电话回访", "现场演示", "整理需求清单", "发送方案", "合同条款沟通", "回款确认"}, i),
			"kind":    pick([]string{"CALL", "MEETING", "TASK"}, i), p.col: ref(p.ref), "assignee_id": SAL[2*t+i%2], "team_id": TEAM[t],
			"planned_at": ts(-10+i, 9), "due_at": ts(-10+i, 18), "priority": pick([]string{"HIGH", "MEDIUM", "LOW"}, i), "remind_hours": 24}})
	}
	table("crm_task", tkr)
	var begin, finish, cancel []string
	var finishNote []Rec
	for i := 0; i < 28; i++ {
		r := fmt.Sprintf("TSK-202611-%05d", i+1)
		switch tstate[i] {
		case "DOING":
			begin = append(begin, r)
		case "DONE":
			begin, finish = append(begin, r), append(finish, r)
			finishNote = append(finishNote, Rec{Ref: r, Values: M{"result_note": "已完成，客户反馈良好（演示）"}})
		case "CANCELLED":
			cancel = append(cancel, r)
		}
	}
	transition("crm_task", "begin", begin)
	table("crm_task", finishNote, "patch")
	transition("crm_task", "finish", finish)
	transition("crm_task", "cancel_todo", cancel)
	var acr []Rec
	for i := 0; i < 48; i++ {
		p := parents[(i*5)%len(parents)]
		t := teamFor(p, i)
		v := M{"subject": pick([]string{"电话沟通需求", "现场拜访", "邮件发送资料", "微信答疑", "会议纪要", "方案讲解"}, i),
			p.col: ref(p.ref), "assignee_id": SAL[2*t+i%2], "channel": pick([]string{"CALL", "VISIT", "EMAIL", "WECHAT", "MEETING", "OTHER"}, i),
			"body":        fmt.Sprintf("与客户沟通了当前进展和下一步安排（虚构演示记录 %d）。", i+1),
			"occurred_at": ts(-45+i, 10+i%6), "next_follow_at": opt(i%4 != 0, ts(3+i%10, 10))}
		acr = append(acr, Rec{Ref: fmt.Sprintf("ACT-202611-%05d", i+1), Values: v})
	}
	table("crm_activity", acr)

	// ------------------------------------------------------------ collaborators and service cases
	type cp struct{ col, ref string }
	cps := []cp{{"account_id", owned[0]}, {"account_id", owned[5]}, {"account_id", owned[9]}, {"opportunity_id", OPP[20]},
		{"opportunity_id", OPP[25]}, {"opportunity_id", OPP[30]}, {"contract_id", conOrder[0]}, {"contract_id", conOrder[4]}}
	var clr []Rec
	for i, c := range cps {
		var a string
		switch c.col {
		case "account_id":
			a = c.ref
		case "opportunity_id":
			a = oppAcc[c.ref]
		default:
			a = cons[c.ref].acc
		}
		level := "WRITE"
		if i%2 == 1 {
			level = "READ"
		}
		clr = append(clr, Rec{Ref: fmt.Sprintf("COL-%02d", i+1), Values: M{c.col: ref(c.ref),
			"member_id": SAL[(2*teamOf[a]+2)%6], "access_level": level}})
	}
	table("crm_collaborator", clr)
	cstates := []string{"OPEN", "OPEN", "WORKING", "WORKING", "RESOLVED", "RESOLVED", "CLOSED", "CLOSED"}
	subjects := []string{"终端无法联网", "报表导出缓慢", "账号权限申请", "接口对接咨询", "打印模板调整", "升级前备份咨询", "设备更换", "数据导入失败"}
	var csr, solution []Rec
	var w, rv, cl []string
	for i, s := range cstates {
		a := pick(owned, i*2)
		r := fmt.Sprintf("CASE-202611-%05d", i+1)
		csr = append(csr, Rec{Ref: r, Values: M{"subject": subjects[i], "account_id": ref(a), "contact_id": ref(contactOf[a][0]),
			"priority": pick([]string{"HIGH", "MEDIUM", "LOW"}, i), "assignee_id": SAL[2*teamOf[a]+i%2],
			"body": fmt.Sprintf("客户反馈的问题描述（虚构演示 %d）。", i+1)}})
		if s != "OPEN" {
			w = append(w, r)
		}
		if s == "RESOLVED" || s == "CLOSED" {
			rv = append(rv, r)
			solution = append(solution, Rec{Ref: r, Values: M{"solution": "已按方案处理并经客户确认（演示）"}})
		}
		if s == "CLOSED" {
			cl = append(cl, r)
		}
	}
	table("crm_service_case", csr)
	transition("crm_service_case", "accept", w)
	table("crm_service_case", solution, "patch")
	transition("crm_service_case", "resolve", rv)
	transition("crm_service_case", "close", cl)

	doc := M{"format": "crm-demo-data-v1", "fictional": true,
		"note": "全部为虚构数据。ref 是演示数据内的稳定业务编号；以 @ 开头的取值引用对应 ref。" +
			"服务端取号字段（客户编号等）由系统生成，加载器按 ref 建立映射并核对生成值。",
		"as_of": today.Format("2006-01-02"), "tables": entries}
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err := enc.Encode(doc); err != nil {
		panic(err)
	}
	if err := os.WriteFile("demo-data.json", []byte(b.String()), 0o644); err != nil {
		panic(err)
	}
	for _, e := range entries {
		fmt.Println(e.Table, e.Op, len(e.Records))
	}
}
