-- 系统公告表对齐平台标准字段：创建人、创建时间、修改时间、修改人、启用标志。
ALTER TABLE public.a_announcement RENAME COLUMN created_by TO ownerid;
ALTER TABLE public.a_announcement RENAME COLUMN created_at TO creationdate;
ALTER TABLE public.a_announcement RENAME COLUMN updated_at TO modifieddate;
ALTER TABLE public.a_announcement ADD COLUMN modifierid bigint;
ALTER TABLE public.a_announcement ADD COLUMN isactive text NOT NULL DEFAULT 'Y' CHECK (isactive IN ('Y', 'N'));
