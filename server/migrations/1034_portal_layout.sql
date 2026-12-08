-- 门户组件的运行时布局子配置。个人和角色分别引用本地用户和组，随门户删除。
CREATE TABLE public.sys_portal_layout (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    portal_id bigint NOT NULL REFERENCES public.sys_portal(id) ON DELETE CASCADE,
    user_id bigint REFERENCES public.bos_user(id) ON DELETE CASCADE,
    group_id bigint REFERENCES public.bos_group(id) ON DELETE CASCADE,
    components jsonb NOT NULL CHECK (jsonb_typeof(components) = 'array'),
    CHECK (num_nonnulls(user_id, group_id) = 1),
    UNIQUE (portal_id, user_id),
    UNIQUE (portal_id, group_id)
);
