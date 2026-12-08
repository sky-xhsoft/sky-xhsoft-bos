-- F5-07 system IDs 188028–188102. Only configuration is seeded.
alter table public.sys_table add column source_key text, add column source_props jsonb;

-- Use the same module, category and permission origin as the former menu entries.
with origin as (
    select sys_tablecategory_id,orderno from public.sys_table where lower(name)='sys_option'
)
insert into public.sys_table
    (id,name,description,sys_tablecategory_id,orderno,ismenuobj,mask,isactive,source_key,source_props)
select f.id,f.name,f.label,o.sys_tablecategory_id,o.orderno+f.position,'N','AMDQ','Y',f.source,'{"version":1}'
from origin o cross join (values
    (188028,'MU_FAVORITE','我的收藏夹',1,'favorites.menu'),
    (188029,'U_FAVORITE','收藏夹',2,'favorites.link')
) f(id,name,label,position,source);

insert into public.sys_limitvalue_group(id,name,isactive)
values (188030,'FAVORITE_TYPE','Y'), (188031,'FAVORITE_TARGET','Y'), (188032,'FORM_VIRTUAL_SOURCE','Y');

insert into public.sys_limitvalue(id,sys_limitvalue_group_id,orderno,value,description,isactive) values
    (188033,188030,10,'menu','菜单','Y'),(188034,188030,20,'report','报表','Y'),
    (188035,188030,30,'file','文件','Y'),(188036,188030,40,'link','链接','Y'),
    (188037,188031,10,'_blank','新窗口','Y'),(188038,188031,20,'_self','自身窗口','Y'),
    (188039,188031,30,'_parent','父窗口','Y'),(188040,188031,40,'_top','顶层窗口','Y'),
    (188041,188031,50,'_popup','弹出窗口','Y'),
    (188042,188032,10,'favorites.menu','菜单收藏','Y'),
    (188043,188032,20,'favorites.link','链接收藏','Y');

with fields(position,key,label,coltype,mask,required,modifiable,defaultvalue,option_group,kind) as (values
    (1,'ID','ID','NUMBER(18)','0000000000','N','N',null,null,null),
    (2,'TABLE','收藏来源表单','VARCHAR2(200)','1110111111','N','N',null,null,'favorites.menu'),
    (3,'NAME','菜单名称','VARCHAR2(200)','1111111111','N','Y',null,null,null),
    (4,'TYPE','类型','VARCHAR2(10)','0000100000','Y','N',null,188030,null),
    (5,'ORDER','菜单排序','NUMBER(10)','1111111111','Y','Y','0',null,null),
    (6,'LINK','菜单链接','VARCHAR2(1000)','1010111111','Y','N',null,null,'favorites.menu'),
    (6,'LINK','菜单链接','VARCHAR2(1000)','1111111111','N','Y',null,null,'favorites.link'),
    (7,'TARGET','目标窗口','VARCHAR2(10)','1111011111','Y','Y','_self',188031,'favorites.link'),
    (8,'PUBLIC','公用','BOOLEAN','1111111111','Y','Y','false',null,null),
    (9,'ACTIVE','可用','BOOLEAN','1111111111','Y','Y','true',null,null),
    (10,'VERSION','版本','NUMBER(18)','0000000000','Y','N',null,null,null),
    (11,'OWNERID','创建人','NUMBER(18)','0010000000','Y','N',null,null,null),
    (12,'MODIFIERID','修改人','NUMBER(18)','0010000000','Y','N',null,null,null),
    (13,'CREATIONDATE','创建时间','DATETIME','0010000000','Y','N',null,null,null),
    (14,'MODIFIEDDATE','修改时间','DATETIME','0010100000','Y','N',null,null,null),
    (15,'SEARCH','搜索名称或链接','VARCHAR2(1200)','0000001000','Y','N',null,null,null)
), projected as (
    select t.id as form_id,t.name as form,f.*,
        case when t.source_key='favorites.menu' and f.key='PUBLIC' then '0000100000' else f.mask end as field_mask,
        case when t.source_key='favorites.link' and f.key='NAME' then 'VARCHAR2(30)' else f.coltype end as field_type
    from public.sys_table t join fields f on f.kind is null or t.source_key=f.kind
    where t.id in (188028,188029)
)
insert into public.sys_column
    (id,sys_table_id,dbname,name,description,coltype,mask,orderno,nullable,modifiable,obtainmanner,defaultvalue,sys_limitvalue_group_id,displaytype,isactive)
select 188065+row_number() over(order by form_id,position),form_id,key,form||'.'||key,label,field_type,field_mask,
    position*10,required,case when form='MU_FAVORITE' and key='PUBLIC' then 'N' else modifiable end,
    'byPage',defaultvalue,option_group,'text','Y'
from projected;

insert into public.sys_column
    (id,sys_table_id,dbname,name,description,coltype,mask,orderno,nullable,modifiable,obtainmanner,sys_limitvalue_group_id,displaytype,isactive)
select f.id,t.id,f.key,t.name||'.'||f.key,f.label,f.coltype,'1111011001',60100+f.id-188095,'Y','Y',
    'byPage',f.option_group,f.displaytype,'Y'
from public.sys_table t cross join (values
    (188095,'SOURCE_KEY','数据源','VARCHAR2(30)',188032,'select'),
    (188096,'SOURCE_PROPS','数据源契约','VARCHAR2(200)',null,'text')
) f(id,key,label,coltype,option_group,displaytype) where lower(t.name)='sys_table';

update public.sys_table t set pk_column_id=f.id,ak_column_id=n.id,dk_column_id=n.id,bos_layouts=(
    select jsonb_build_array(jsonb_build_object('id',0,'name','标准视图',
        'conditions',jsonb_agg(jsonb_build_object('c',c.name,'d',c.description) order by c.orderno) filter(where c.dbname in ('TYPE','SEARCH')),
        'selections',jsonb_agg(jsonb_build_object('c',c.name,'d',c.description) order by c.orderno) filter(where c.dbname in ('NAME','TYPE','ORDER','LINK','PUBLIC','ACTIVE','MODIFIEDDATE')),
        'orders',jsonb_build_array(jsonb_build_object('c',t.name||'.ORDER','t',true))))
    from public.sys_column c where c.sys_table_id=t.id)
from public.sys_column f,public.sys_column n
where t.id in (188028,188029) and f.sys_table_id=t.id and f.dbname='ID' and n.sys_table_id=t.id and n.dbname='NAME';

insert into public.sys_form_ui_binding(id,sys_table_id,slot,component_key)
select f.id,t.id,f.slot,f.component
from public.sys_table t cross join lateral (values
    (188097+(t.id-188028)*2,'object-fields','t-favorite-fields'),
    (188098+(t.id-188028)*2,'list-body','t-favorite-list')
) f(id,slot,component)
where t.id in (188028,188029);

insert into public.sys_directory(id,name,description,sys_tablecategory_id,nav_view_table_id,isactive)
select 188101+(id-188028),'C_'||name,description,sys_tablecategory_id,id,'Y'
from public.sys_table where id in (188028,188029);

with defaults(relation_name,id,properties) as (
    select 'sys_table',id,to_jsonb(t) from public.sys_table t where id in (188028,188029)
    union all select 'sys_limitvalue_group',id,to_jsonb(g) from public.sys_limitvalue_group g where id in (188030,188031,188032)
    union all select 'sys_limitvalue',id,to_jsonb(v) from public.sys_limitvalue v where id between 188033 and 188043
    union all select 'sys_column',id,to_jsonb(c) from public.sys_column c where id between 188066 and 188096
    union all select 'sys_form_ui_binding',id,to_jsonb(b) from public.sys_form_ui_binding b where id between 188097 and 188100
    union all select 'sys_directory',id,to_jsonb(d) from public.sys_directory d where id between 188101 and 188102
)
insert into public.bos_form_upgrade_property(relation_name,record_id,property,applied_value,product_value,customized)
select d.relation_name,d.id,p.key,p.value,p.value,false
from defaults d cross join lateral jsonb_each(d.properties-'id') p;

-- Replay an older publication with the shipped virtual forms, following that
-- publication's own option category. Personal rows never enter the snapshot.
create function public.bos_favorite_compat(s jsonb) returns jsonb
language plpgsql stable set search_path=pg_catalog as $$
declare relation text; source jsonb; records jsonb;
begin
    if s ? 'favorite_forms_1044' or exists(
        select from jsonb_array_elements(s->'sys_table') t where t ? 'source_key'
    ) then
        return s;
    end if;
    select t into source from jsonb_array_elements(s->'sys_table') t where lower(t->>'name')='sys_option';
    if source is null then return s; end if;
    for relation in select unnest(array['sys_table','sys_column','sys_directory','sys_form_ui_binding','sys_limitvalue_group','sys_limitvalue']) loop
        select coalesce(jsonb_agg(row), '[]') into records from (
            select case when relation='sys_table' or relation='sys_directory'
                then jsonb_set(row,'{sys_tablecategory_id}',source->'sys_tablecategory_id') else row end row
            from (
                select jsonb_object_agg(property,product_value)||jsonb_build_object('id',record_id) row
                from public.bos_form_upgrade_property
                where relation_name=relation and record_id between 188028 and 188102
                  and not (relation='sys_column' and record_id in (188095,188096))
                group by record_id
            ) shipped
        ) ready;
        s := jsonb_set(s,array[relation],coalesce(s->relation,'[]')||records);
    end loop;
    return s;
end $$;
