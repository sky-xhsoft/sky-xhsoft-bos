-- U1 updates existing field definitions only. No new system IDs allocated
-- (last assigned 187927, U1 reservation 187928–188027 unused).
ALTER TABLE public.ad_tablesql
    ADD COLUMN preview_source text CHECK (preview_source IN ('R','S')),
    ADD COLUMN execution_error text,
    ADD COLUMN last_execution jsonb;

ALTER TABLE public.ad_table ALTER COLUMN ismenuobj SET DEFAULT 'Y';
UPDATE public.ad_column SET defaultvalue='Y' WHERE id=11068 AND ad_table_id=10010 AND dbname='ISMENUOBJ';
UPDATE public.ad_column SET coltype='VARCHAR2(63)' WHERE id=121 AND ad_table_id=10010 AND dbname='NAME';
UPDATE public.ad_column SET mask='0000000000', nullable='Y' WHERE id=1461 AND ad_table_id=10101 AND dbname='SQLACTION';
UPDATE public.ad_column SET mask='1010011001', modifiable='N' WHERE id IN (1458,1460) AND ad_table_id=10101;
COMMENT ON TABLE public.ad_tablesql IS '草稿表SQL预览与记录；执行时按定义重新生成，仅允许建表与补列。';
