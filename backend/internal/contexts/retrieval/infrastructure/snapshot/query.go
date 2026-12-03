package snapshot

import (
	"context"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"interview-agents/internal/contexts/retrieval/domain"
	"strings"
)

// ScopedQuery 在同一查询校验权限、生效版本和可证明的元数据过滤条件。
func ScopedQuery(ctx context.Context, db *gorm.DB, table string, tenant uint64, kbs []uint64, compiled domain.CompiledMetadataFilter) (*gorm.DB, error) {
	if table != "kb_document_chunk_snapshot" && table != "kb_document_outline_node" {
		return nil, errors.New("无效快照表")
	}
	if tenant == 0 || len(kbs) == 0 {
		return nil, errors.New("缺少租户或授权知识库")
	}

	if db == nil {
		return nil, errors.New("摘要数据库未连接")
	}
	q := db.WithContext(ctx).Table(table+" AS x").
		Joins("JOIN kb_document d ON d.id=x.document_id AND d.active_version=x.version AND d.kb_id=x.kb_id AND d.tenant_id=x.tenant_id").
		Joins("JOIN kb_knowledge_base k ON k.id=d.kb_id AND k.tenant_id=d.tenant_id").
		Joins("JOIN rag_tenant t ON t.id=k.tenant_id AND t.status='active'").
		Joins("JOIN rag_tenant_kb_permission p ON p.kb_id=k.id AND p.tenant_id=t.id AND p.permission IN ?", []string{"read", "write", "admin"}).
		Where("x.tenant_id=? AND x.kb_id IN ? AND d.deleted=0 AND k.status='active'", tenant, kbs)
	if !compiled.Applied {
		return q, nil
	}
	// 只接受编译器规范化后的值。快照无法证明的属性不提供树候选。
	var filter map[string]map[string]any
	dec := json.NewDecoder(strings.NewReader(compiled.CanonicalJSON))
	dec.UseNumber()
	if err := dec.Decode(&filter); err != nil {
		return nil, err
	}
	if len(filter) == 0 {
		return nil, errors.New("已启用的快照过滤条件为空")
	}
	for field, ops := range filter {
		if len(ops) == 0 {
			return nil, errors.New("快照过滤操作为空")
		}
		// 版本切片入库时将缺省的文档分类固定为空字符串。
		column, ok := map[string]string{"document_id": "d.id", "file_name": "d.file_name", "category": "''"}[field]
		if !ok {
			return q.Where("1=0"), nil
		}
		if field == "file_name" && db.Dialector.Name() == "mysql" {
			column = "BINARY d.file_name"
		}
		for op, value := range ops {
			switch op {
			case "eq":
				q = q.Where(column+"=?", value)
			case "in":
				q = q.Where(column+" IN ?", value)
			default:
				return nil, errors.New("不支持的快照过滤条件")
			}
		}
	}
	return q, nil
}
