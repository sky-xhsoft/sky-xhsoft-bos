-- F6-GAP / G1: managed action steps "batch_update" and "batch_delete" work on the child rows of
-- a relation. The step keeps its target table, relation and result alias; the child's reference
-- field, the row limit and the filters live in this document, validated at publication:
-- {"field":"customer_id","limit":200,"where":[{"field":"kind","op":"eq","value":"temp"}]}.
-- No system IDs are used. The runtime copy gains the column through the publication projection.
alter table public.sys_action_step add column batch jsonb;
