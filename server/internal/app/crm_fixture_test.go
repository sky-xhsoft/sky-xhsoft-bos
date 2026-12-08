package app

// Resolve package and business records in the current test database. The G9
// installer allocates local identifiers independently for every installation.
func (c *apiTest) fixtureID(query string, args ...any) int64 {
	c.t.Helper()
	var id int64
	if err := c.db.QueryRow(c.t.Context(), query, args...).Scan(&id); err != nil {
		c.t.Fatal(query, err)
	}
	return id
}
func (c *apiTest) crmItem(key string) int64 {
	c.t.Helper()
	return c.fixtureID("select local_id from xhsky_package_item where package_key='crm' and stable_key=$1", key)
}
func (c *apiTest) fixtureAccount(name string) int64 {
	c.t.Helper()
	return c.fixtureID("select id from crm_account where name=$1", name)
}
func (c *apiTest) fixtureContact(name string) int64 {
	c.t.Helper()
	return c.fixtureID("select id from crm_contact where name=$1", name)
}

func (c *apiTest) crmReport(name string) int64 {
	c.t.Helper()
	return c.fixtureID("select t.id from re_v_cxtab t join re_v_cxtab_category c on c.id=t.re_cxtab_category_id where c.name='客户关系分析' and t.name=$1", name)
}
