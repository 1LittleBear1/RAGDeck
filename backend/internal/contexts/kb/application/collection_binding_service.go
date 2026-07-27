package application

import (
	"context"

	"interview-agents/internal/contexts/kb/domain"
)

// CollectionBindingService collection 绑定应用服务。
// 封装 lazy assign、config fallback、多 KB 按 collection 分组检索的编排逻辑。
//
// 保留行为：
//   - lazy assign：当 KB 的 VectorCollection 为空时，按 DefaultCollectionName(kbID)
//     生成默认名称并持久化到 vector_collection 字段。
//   - config fallback：当 KB 不存在或分配失败时，回退到配置中的 collection。
//   - 多 collection target：相同 collection 的 KB 合并到同一检索分组。
type CollectionBindingService struct {
	kbRepo domain.KnowledgeBaseRepository
	policy domain.CollectionAssignmentPolicy
}

// NewCollectionBindingService 创建 collection 绑定服务。
func NewCollectionBindingService(kbRepo domain.KnowledgeBaseRepository, policy domain.CollectionAssignmentPolicy) *CollectionBindingService {
	return &CollectionBindingService{
		kbRepo: kbRepo,
		policy: policy,
	}
}

// Assign 确保 KB 已分配 collection。
// 若 VectorCollection 已存在则直接返回（lazy assign 已完成）。
// 若为空则生成默认名称并持久化（lazy assign），返回分配后的 collection。
// 与 handler.ensureKnowledgeBaseCollectionAssigned 保持一致。
func (s *CollectionBindingService) Assign(ctx context.Context, kb *domain.KnowledgeBase) (string, error) {
	if kb == nil {
		return "", nil
	}
	existing := s.policy.ResolveCollectionForKB(kb)
	if existing != "" {
		return existing, nil
	}

	collection := domain.DefaultCollectionName(kb.ID)
	if err := s.kbRepo.UpdateCollection(ctx, kb.ID, collection); err != nil {
		return "", err
	}
	kb.VectorCollection = collection
	return collection, nil
}

// ResolveForIngest 解析入库 collection。
// 与 handler.resolveKnowledgeBaseCollectionByID 和 ragqueue.resolveKnowledgeBaseCollectionForIngest 保持一致：
//   - kbID 为 0 时返回 config fallback。
//   - KB 存在且能分配时返回分配后的 collection。
//   - KB 不存在或分配失败时返回 config fallback。
func (s *CollectionBindingService) ResolveForIngest(ctx context.Context, kbID uint64, preferred string) (string, error) {
	if kbID == 0 {
		return s.policy.FallbackCollection(), nil
	}

	kb, err := s.kbRepo.GetByID(ctx, kbID)
	if err == nil && kb != nil {
		collection, assignErr := s.Assign(ctx, kb)
		if assignErr == nil {
			return collection, nil
		}
	}

	return s.policy.FallbackCollection(), nil
}

// ResolveForRetrieve 解析检索 collection。
// 与 handler.resolveKnowledgeBaseCollectionByID 保持一致：
//   - kbID 为 0 时返回 config fallback。
//   - KB 存在且能分配时返回分配后的 collection。
//   - KB 不存在或分配失败时返回 config fallback。
func (s *CollectionBindingService) ResolveForRetrieve(ctx context.Context, kbID uint64) string {
	if kbID == 0 {
		return s.policy.FallbackCollection()
	}

	kb, err := s.kbRepo.GetByID(ctx, kbID)
	if err == nil && kb != nil {
		collection, assignErr := s.Assign(ctx, kb)
		if assignErr == nil {
			return collection
		}
	}

	return s.policy.FallbackCollection()
}

// BuildRetrieveTargets 构建多 KB 检索目标列表。
// 与 handler.buildKnowledgeBaseRetrieveTargets 保持一致：
//   - 按 ID 批量加载 KB。
//   - 对每个 KB 执行 lazy assign。
//   - 按 collection 分组，返回 targets 和 label（用于 metrics 标记）。
func (s *CollectionBindingService) BuildRetrieveTargets(ctx context.Context, kbIDs []uint64) ([]domain.RetrieveTarget, string, error) {
	if len(kbIDs) == 0 {
		return nil, "", nil
	}

	kbs, err := s.kbRepo.ListByIDs(ctx, kbIDs)
	if err != nil {
		return nil, "", err
	}

	byID := make(map[uint64]*domain.KnowledgeBase, len(kbs))
	for _, kb := range kbs {
		if kb != nil {
			byID[kb.ID] = kb
		}
	}

	bindings := make([]domain.CollectionBinding, 0, len(kbIDs))
	for _, kbID := range kbIDs {
		kb := byID[kbID]
		if kb == nil {
			continue
		}
		collection, assignErr := s.Assign(ctx, kb)
		if assignErr != nil {
			return nil, "", assignErr
		}
		bindings = append(bindings, domain.CollectionBinding{
			KBID:             kbID,
			VectorCollection: collection,
		})
	}

	targets, label := domain.MergeRetrieveTargets(bindings)
	return targets, label, nil
}
