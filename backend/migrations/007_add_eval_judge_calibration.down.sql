DROP TABLE IF EXISTS kb_eval_judge_result;
DROP INDEX idx_kb_eval_dataset_purpose ON kb_eval_dataset;
ALTER TABLE kb_eval_dataset DROP COLUMN purpose;
