-- H9. System parameter IDs 189600–189601 (H9 reserved 189600–189699).
-- No system form, field or directory IDs allocated.

-- APP-02: the environment badge on the login page and the signed-in shell.
-- Blank values hide it (GET /login/modules, POST /login, GET /me).
insert into public.sys_param(id,sys_client_id,sys_org_id,order_no,name,description,valuetype,parmtype,
    valuelist,description_dis,defaultvalue,value,is_show,status,isactive,version,apply_mode,
    effective_value,applied_version,is_check)
select p.id,1,1,p.n,p.name,p.label,'S','本地界面','不限制','不限制',p.v,p.v,'Y',1,'Y',1,'immediate',p.v,1,'N'
from (values
    (189600,2,'portal.environment_name','环境名称（登录页与顶栏显示，留空不显示）','开发环境'),
    (189601,3,'portal.environment_short','环境简称（窄屏工具栏显示，留空不显示）','R0')
) p(id,n,name,label,v)
where not exists(select from public.sys_param o where o.name=p.name and o.sys_client_id=1);

-- LST-01: the four list configuration forms initially query available rows.
-- The table-level list default (SYS_TABLE.PROPS list_defaults) replaces the
-- client-side filter. Every layout, personal or new view inherits it, and it
-- overrides a layout's own isactive default exactly as the client did. A site
-- that changed PROPS keeps its value; the upgrade ledger records the skip.
select public.xhsky_upgrade_system_form('1057_environment_and_list_defaults.sql','sys_table',t.id,
    '{"props":null}','{"props":"{\"list_defaults\":{\"isactive\":\"Y\"}}"}',jsonb_build_object('name',t.name))
from public.sys_table t
where t.id between 1 and 999999
  and lower(t.name) in ('sys_listdataconf','sys_listuiconf','sys_objuiconf','sys_dw_tools');

-- HOME-03: widget titles come only from sys_home_widget.label.
update public.xhsky_form_upgrade_property p
set applied_value=to_jsonb(x.label),product_value=to_jsonb(x.label)
from (select id,case component_key when 'inbox' then '待审批单据' when 'favorites' then '收藏夹'
        else widget_key end label
      from public.sys_home_widget where btrim(label)='') x
where p.relation_name='sys_home_widget' and p.record_id=x.id and p.property='label' and not p.customized;
update public.sys_home_widget set label=case component_key when 'inbox' then '待审批单据'
    when 'favorites' then '收藏夹' else widget_key end
where btrim(label)='';
alter table public.sys_home_widget add constraint sys_home_widget_label_required check (btrim(label)<>'');
