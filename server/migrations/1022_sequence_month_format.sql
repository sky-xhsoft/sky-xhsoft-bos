-- F2-G10: update the existing system field (104); no new system IDs.
SELECT public.bos_upgrade_system_form(
    '1022_sequence_month_format.sql', 'sys_column', 104,
    '{"comments":null,"show_comments":"N"}',
    '{"comments":"可用 {yyyyMM}（UTC 年月）、{yyyyMMdd}（UTC 年月日）、{next} 或 {next:宽度}（1–99 位，左侧补零）。留空使用 {next}。按月重新编号请选择 M 周期，例如 ORD-{yyyyMM}-{next:5}。","show_comments":"Y"}',
    '{"sys_table_id":10008,"table_name":"SYS_SEQUENCE","dbname":"VFORMAT"}'
);
