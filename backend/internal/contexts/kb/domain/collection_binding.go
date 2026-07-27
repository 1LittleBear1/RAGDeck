package domain

import (
	"fmt"
	"strings"
)

// DefaultCollectionName 返回知识库的默认 collection 名称。
// 与 milvus.DefaultKnowledgeBaseCollectionName 保持一致：kbID 为 0 时返回 "kb_unknown_docs"。
func DefaultCollectionName(kbID uint64) string {
	if kbID == 0 {
		return "kb_unknown_docs"
	}
	return fmt.Sprintf("kb_%d_docs", kbID)
}

// CollectionBinding 知识库与向量 collection 的绑定关系。
// 对应 model.KBKnowledgeBase.VectorCollection 字段及其 lazy assign 行为。
type CollectionBinding struct {
	KBID             uint64
	VectorCollection string
}

// RetrieveTarget 检索目标，描述一组 KB 共享同一 collection 的检索分组。
// 与 handler.kbRetrieveTarget 保持一致，支持多 KB 按 collection 分组检索。
type RetrieveTarget struct {
	Collection string
	KBIDs      []uint64
}

// CollectionAssignmentPolicy collection 分配策略，封装 lazy assign 和 config fallback 语义。
//
// 保留行为：
//   - lazy assign：当 KB 的 VectorCollection 为空时，按 DefaultKnowledgeBaseCollectionName(kbID)
//     生成默认名称并持久化到 vector_collection 字段。
//   - config fallback：当 KB 不存在或分配失败时，回退到配置中的 knowledge collection，
//     再回退到配置中的默认 collectionName。
//
// 注意：本轮不把 index lifecycle 纳入 KB，不给 kb_index_registry 引入 kb_id 语义。
type CollectionAssignmentPolicy struct {
	// ConfigKnowledgeCollection 配置中的 knowledge collection 名称（config.Global.Milvus.GetCollection("knowledge")）。
	ConfigKnowledgeCollection string
	// ConfigDefaultCollection 配置中的默认 collection 名称（config.Global.Milvus.CollectionName）。
	ConfigDefaultCollection string
}

// ResolveCollectionForKB 解析单个 KB 的 collection。
// 若 VectorCollection 已存在则直接返回（lazy assign 已完成）。
// 若为空则返回空字符串，由调用方（application 层）触发 lazy assign 持久化。
func (p CollectionAssignmentPolicy) ResolveCollectionForKB(kb *KnowledgeBase) string {
	if kb == nil {
		return p.FallbackCollection()
	}
	collection := strings.TrimSpace(kb.VectorCollection)
	if collection != "" {
		return collection
	}
	return ""
}

// FallbackCollection 返回 config fallback collection。
// 优先使用 knowledge collection，其次使用默认 collectionName。
// 与 handler.resolveKnowledgeBaseCollectionByID 的 fallback 逻辑保持一致。
func (p CollectionAssignmentPolicy) FallbackCollection() string {
	fallback := strings.TrimSpace(p.ConfigKnowledgeCollection)
	if fallback == "" {
		fallback = strings.TrimSpace(p.ConfigDefaultCollection)
	}
	return fallback
}

// ResolveCollectionForKBID 解析指定 KBID 的 collection，KB 不存在时返回 fallback。
// 与 handler.resolveKnowledgeBaseCollectionByID 的 fallback 路径保持一致。
func (p CollectionAssignmentPolicy) ResolveCollectionForKBID(kbID uint64, kb *KnowledgeBase, assignedCollection string) string {
	if kbID == 0 {
		return p.FallbackCollection()
	}
	if kb != nil && assignedCollection != "" {
		return assignedCollection
	}
	return p.FallbackCollection()
}

// MergeRetrieveTargets 将多个 KB 合并为按 collection 分组的检索目标列表。
// 与 handler.buildKnowledgeBaseRetrieveTargets 保持一致的分组语义：
//   - 相同 collection 的 KB 合并到同一个 RetrieveTarget。
//   - 返回 collections 标签用于 metrics 标记。
//
// 注意：lazy assign 由调用方在传入前完成，本函数只做分组。
func MergeRetrieveTargets(bindings []CollectionBinding) ([]RetrieveTarget, string) {
	if len(bindings) == 0 {
		return nil, ""
	}

	targets := make([]RetrieveTarget, 0)
	byCollection := make(map[string]int)
	collections := make([]string, 0)
	for _, b := range bindings {
		collection := strings.TrimSpace(b.VectorCollection)
		if collection == "" {
			continue
		}
		if index, ok := byCollection[collection]; ok {
			targets[index].KBIDs = append(targets[index].KBIDs, b.KBID)
			continue
		}
		byCollection[collection] = len(targets)
		targets = append(targets, RetrieveTarget{
			Collection: collection,
			KBIDs:      []uint64{b.KBID},
		})
		collections = append(collections, collection)
	}

	if len(targets) == 0 {
		return nil, ""
	}

	label := targets[0].Collection
	if len(collections) > 1 {
		label = "multi:" + strings.Join(collections, ",")
	}
	return targets, label
}
