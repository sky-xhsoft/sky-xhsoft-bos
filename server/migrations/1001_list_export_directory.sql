-- 导出目录：列表“更多 → 导出”的文件像原系统一样保存在用户自己的导出目录中，直到用户删除。
-- 其它临时产物（打印预览、错误回报等）不受影响，仍按 expires_at 过期。
ALTER TABLE public.a_list_artifact ADD COLUMN in_export_dir boolean NOT NULL DEFAULT false;
CREATE UNIQUE INDEX a_list_artifact_export_dir_name ON public.a_list_artifact (actor_id, filename) WHERE in_export_dir;
