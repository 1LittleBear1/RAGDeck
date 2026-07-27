package domain

// 审计 action 常量（与历史 governance 实现保持一致，不修改对外 wire value）。
// 用于审计事件记录，标识每个操作类型。
const (
	ActionKBCreate           = "kb_create"
	ActionDocumentUpload     = "document_upload"
	ActionDocumentDelete     = "document_delete"
	ActionIngestRetry        = "ingest_retry"
	ActionIngestCancel       = "ingest_cancel"
	ActionRetrieveQuery      = "retrieve_query"
	ActionTraceView          = "trace_view"
	ActionEvalRunCreate      = "eval_run_create"
	ActionReportExport       = "report_export"
	ActionStrategyFlagUpdate = "strategy_flag_update"
	ActionStrategyRollback   = "strategy_rollback"
	ActionExperimentUpdate   = "experiment_update"
	ActionExperimentRollback = "experiment_rollback"
	ActionCollectionRebuild  = "collection_rebuild"
	ActionCollectionSwitch   = "collection_switch"
	ActionCollectionRollback = "collection_rollback"
	ActionAlertAck           = "alert_ack"
	ActionAlertResolve       = "alert_resolve"
	ActionPermissionChange   = "permission_change"
)
