-- Group/directory row policy. Existing grants keep their original operation scopes.
-- No system metadata IDs are allocated.
ALTER TABLE public.b_groupperm ADD COLUMN relation_policy jsonb NOT NULL DEFAULT '{"enabled":false}'::jsonb
    CHECK (jsonb_typeof(relation_policy) = 'object' AND relation_policy ? 'enabled'
           AND jsonb_typeof(relation_policy->'enabled') = 'boolean');
