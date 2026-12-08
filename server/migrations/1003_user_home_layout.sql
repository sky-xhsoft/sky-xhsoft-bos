-- 工作首页布局：每个用户一行，components 为已开启的组件键，数组顺序即显示顺序。
-- 没有行时使用默认布局（见 internal/app/home_layout.go）。
CREATE TABLE public.a_home_layout (
    actor_id bigint PRIMARY KEY,
    components jsonb NOT NULL,
    updated_at timestamp with time zone NOT NULL DEFAULT now()
);
