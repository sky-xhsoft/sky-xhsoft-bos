-- H10 reserved 189900–189999. Directory field NAV_HOME 189900.
-- The CRM home page and opportunity board are configured by the CRM sample
-- package (page:dashboard, page:board); the kernel keeps no module pages.

-- A directory entry can be its subsystem's home when the subsystem has none.
alter table public.sys_directory add column nav_home boolean;
insert into public.sys_column(id,sys_table_id,dbname,name,description,coltype,orderno,nullable,
    mask,obtainmanner,modifiable,displaytype,isactive)
select 189900,id,'NAV_HOME',name||'.NAV_HOME','作为子系统首页','BOOLEAN',223,'Y',
    '1111111000','byPage','Y','text','Y'
from public.sys_table where id=10054;

-- Kanban periods use the business time zone parameter unless a layout sets one.
alter table public.sys_view_layout alter column period_zone drop not null,
    alter column period_zone drop default;
update public.sys_column set nullable='Y', description='期间时区（空为业务时区）' where id=189822;
