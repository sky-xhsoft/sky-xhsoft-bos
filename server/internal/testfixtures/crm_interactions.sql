-- Framework interactions exercised against the installed sample, in test databases only.
UPDATE sys_column SET isindexed='Y'
WHERE id IN (SELECT local_id FROM xhsky_package_item WHERE package_key='crm'
             AND stable_key IN ('crm_account.name','crm_account.team_id'));
-- The 字段 form requires 是否界面显示备注; package-installed columns leave it NULL, which makes
-- the metadata editor refuse any edit of them (CX-6 patches crm_contact.name).
UPDATE sys_column SET show_comments='N'
WHERE show_comments IS NULL AND sys_table_id IN (SELECT id FROM sys_table WHERE name LIKE 'crm\_%');
INSERT INTO crm_team(code,name,manager_id,sys_client_id,sys_org_id,isactive,ownerid)
SELECT 'FIXTURE-B','测试销售二组',manager_id,sys_client_id,sys_org_id,'Y',ownerid
FROM crm_team WHERE code='FIXTURE';
UPDATE crm_account SET industry='TECH', grade='A' WHERE name='夹具客户甲';

DO $fixture$
DECLARE
    form bigint := (SELECT local_id FROM xhsky_package_item WHERE package_key='crm' AND stable_key='crm_contact');
    effect record;
BEGIN
    FOR effect IN SELECT * FROM (VALUES
        (0, '已检查联系人'), (1, '已刷新联系人列表'), (2, '已刷新联系人页面'),
        (3, '/?contact=1'), (4, 'alert(''联系人已检查'')'), (99, '关闭联系人')
    ) AS effects(code, message) LOOP
        EXECUTE format('CREATE FUNCTION public.%I(bigint,jsonb) RETURNS TABLE(code integer,message text)
                        LANGUAGE sql AS %L', 'q4_contact_effect_' || effect.code,
                       format('SELECT %s, %L::text', effect.code, effect.message));
        INSERT INTO sys_action(name,description,sys_table_id,displaytype,actiontype,scripts,isactive)
        VALUES('Q4_CONTACT_SP_' || effect.code, effect.message, form,'objbutton','sp','q4_contact_effect_' || effect.code,'Y');
    END LOOP;
    INSERT INTO sys_action(name,description,sys_table_id,displaytype,actiontype,scripts,urltarget,comments,filter,isactive)
    SELECT 'Q4_CONTACT_' || upper(placement),label,form,placement,kind,script,target,confirmation,predicate,'Y'
    FROM (VALUES
        ('listbutton','联系人链接','url','/?table=$MAINTABLE$&id=$OBJECTID$','_blank',NULL,NULL),
        ('listmenuitem','打开客户列表','js','pc.navigate(''crm_account'')',NULL,NULL,NULL),
        ('objbutton','打开任务程序','adproc','本地演示程序',NULL,NULL,NULL),
        ('objmenuitem','检查当前联系人','sp','q4_contact_effect_0',NULL,'确认检查联系人？',NULL),
        ('tabbutton','显示联系人编号','js','alert(''联系人 $OBJECTID$'')',NULL,NULL,'{"kind":"predicate","field":"isactive","op":"eq","values":["Y"]}'),
        ('treenode','联系人帮助','js','popup_window(''/?from=contact'',''_blank'')',NULL,NULL,NULL),
        ('accord','进入产品列表','js','pc.navigate(''crm_product'')',NULL,NULL,NULL)
    ) AS actions(placement,label,kind,script,target,confirmation,predicate);
END
$fixture$;

-- F3 supplies object and detail templates. A list template exercises filtered and selected printing.
WITH added AS (
    INSERT INTO re_report(id,sys_client_id,name,sys_table_id,reporttype,ismaster,isactive,fileurl)
    SELECT 974071,1,'夹具客户名单',local_id,'L','N','Y','/api/bc/reports/974071/file' FROM xhsky_package_item
    WHERE package_key='crm' AND stable_key='crm_account'
    RETURNING id
)
INSERT INTO bc_report_file(report_id,filename,content)
SELECT id,'accounts.jrxml',convert_to($xml$<jasperReport name="accounts"><field name="NAME"/>
<title><band height="24"><staticText><reportElement width="300" height="24"/><text>客户名单</text></staticText></band></title>
<detail><band height="24"><textField><reportElement width="300" height="24"/><textFieldExpression>$F{NAME}</textFieldExpression></textField></band></detail>
</jasperReport>$xml$,'UTF8') FROM added;
