package infrastructure

import (
	"interview-agents/internal/contexts/retrieval/domain"

	"gorm.io/gorm"
)

// NewDiagnosisPorts 使用给定数据库连接创建诊断所需的两个端口实现。
// 只返回端口，不返回 application 服务，避免 infrastructure 反向依赖 application；
// 端口与应用服务的组装由组合根（api/ragrouter）完成。
func NewDiagnosisPorts(db *gorm.DB) (domain.RetrieveTraceReaderPort, domain.DiagnosisAuditPort, bool) {
	if db == nil {
		return nil, nil, false
	}
	return NewRetrieveTraceRepository(db), NewDiagnosisAuditAdapter(db), true
}
