-- Plan C, C-2: remove the initialization markers retired by S3.
-- System forms and initial grants now come from migrations 1013–1014.
-- Plan A, A4: remove the four entries from metadata_policy.json in this release.
DROP TABLE public.a_security_bootstrap,
           public.b_feature_bootstrap,
           public.c_security_bootstrap,
           public.d_security_bootstrap;
