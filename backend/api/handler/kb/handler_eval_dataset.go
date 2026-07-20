package kb

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"strings"

	"interview-agents/api/response"
	"interview-agents/internal/contexts/evaluation/application"
	"interview-agents/internal/contexts/evaluation/domain"
	"interview-agents/internal/contexts/evaluation/infrastructure/persistence"
	"interview-agents/internal/contexts/evaluation/interfaces"
	myerrors "interview-agents/internal/errors"
	"interview-agents/internal/middleware"
	"interview-agents/internal/model"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
)

var evalDatasetService = application.NewEvalDatasetService(
	persistence.NewEvalDatasetRepository(),
	persistence.NewEvalCaseRepository(),
)

// createEvalDatasetRequest 创建评测数据集请求体。
type createEvalDatasetRequest struct {
	Name        string `json:"name" vd:"len($)>0"` // 数据集名称（必填）
	Description string `json:"description"`        // 数据集描述
	KBID        uint64 `json:"kb_id"`              // 关联知识库 ID
}

// createEvalCaseRequest 创建评测用例请求体。
type createEvalCaseRequest struct {
	CaseKey         string                  `json:"case_key" vd:"len($)>0"` // 用例唯一标识（必填）
	Query           string                  `json:"query" vd:"len($)>0"`    // 查询语句（必填）
	TopK            int                     `json:"top_k"`                  // 返回结果数上限
	RelevantIDs     []string                `json:"relevant_ids"`           // 相关文档 ID 列表
	CitationTargets []domain.CitationTarget `json:"citation_targets"`       // 引用校验目标
	QueryType       string                  `json:"query_type"`             // 查询类型
	Tags            []string                `json:"tags"`                   // 标签列表
	KBIDs           []uint64                `json:"kb_ids"`                 // 检索知识库 ID 列表
	Collection      string                  `json:"collection"`             // Milvus collection 名称
	Notes           string                  `json:"notes"`                  // 备注
}

// evalDatasetListResponse 评测数据集分页列表响应。
type evalDatasetListResponse struct {
	Items    []*domain.EvalDataset `json:"items"`     // 数据集列表
	Total    int64                 `json:"total"`     // 总条数
	Page     int                   `json:"page"`      // 当前页码
	PageSize int                   `json:"page_size"` // 每页条数
}

// evalCaseListResponse 评测用例分页列表响应。
type evalCaseListResponse struct {
	Items    []*domain.EvalCase `json:"items"`     // 用例列表
	Total    int64              `json:"total"`     // 总条数
	Page     int                `json:"page"`      // 当前页码
	PageSize int                `json:"page_size"` // 每页条数
}

// ListEvalDatasets 处理分页列出评测数据集的请求。
// 请求：需管理员权限，支持 kb_id/status/keyword 过滤，page、page_size 经 getPagination 规范化。
// 调用 evalDatasetService.ListDatasets 查询，返回 evalDatasetListResponse。
func ListEvalDatasets(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	page, pageSize := getPagination(c)
	filter := domain.EvalDatasetFilter{
		Page:     page,
		PageSize: pageSize,
	}

	if rawKBID := strings.TrimSpace(string(c.Query("kb_id"))); rawKBID != "" {
		kbID, err := parseUint64(rawKBID, "kb_id")
		if err != nil {
			response.BadRequest(ctx, c, err.Error())
			return
		}
		filter.KBID = &kbID
	}

	if rawStatus := strings.TrimSpace(string(c.Query("status"))); rawStatus != "" {
		status, ok := model.ParseKBEvalDatasetStatus(rawStatus)
		if !ok {
			response.BadRequest(ctx, c, "invalid dataset status")
			return
		}
		statusStr := string(status)
		filter.Status = &statusStr
	}

	if keyword := strings.TrimSpace(string(c.Query("keyword"))); keyword != "" {
		filter.Keyword = &keyword
	}

	items, total, err := evalDatasetService.ListDatasets(ctx, filter)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to list evaluation datasets", err))
		return
	}

	response.Success(ctx, c, evalDatasetListResponse{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}

func CreateEvalDataset(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	var req createEvalDatasetRequest
	if err := c.BindAndValidate(&req); err != nil {
		response.BadRequest(ctx, c, "invalid request: "+err.Error())
		return
	}

	if req.KBID > 0 {
		if _, err := mustKnowledgeBaseExist(req.KBID); err != nil {
			response.ErrorFromErr(ctx, c, err)
			return
		}
	}

	dataset, err := evalDatasetService.CreateDataset(ctx, application.CreateDatasetRequest{
		Name:        req.Name,
		Description: req.Description,
		KBID:        req.KBID,
		CreatedBy:   middleware.GetUserID(c),
	})
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}

	response.Success(ctx, c, dataset)
}

func ListEvalCases(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	datasetID, err := parseDatasetIDParam(c)
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}
	if _, err := mustEvalDatasetExist(ctx, datasetID); err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}

	page, pageSize := getPagination(c)
	filter := domain.EvalCaseFilter{
		DatasetID: datasetID,
		Page:      page,
		PageSize:  pageSize,
	}

	if raw := strings.TrimSpace(string(c.Query("query_type"))); raw != "" {
		filter.QueryType = &raw
	}
	if raw := strings.TrimSpace(string(c.Query("tag"))); raw != "" {
		filter.Tag = &raw
	}
	if raw := strings.TrimSpace(string(c.Query("keyword"))); raw != "" {
		filter.Keyword = &raw
	}
	if raw := strings.TrimSpace(string(c.Query("validation_status"))); raw != "" {
		status, ok := model.ParseKBEvalCaseValidationStatus(raw)
		if !ok {
			response.BadRequest(ctx, c, "invalid validation status")
			return
		}
		statusStr := string(status)
		filter.ValidationStatus = &statusStr
	}

	items, total, err := evalDatasetService.ListCases(ctx, filter)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to list evaluation cases", err))
		return
	}

	response.Success(ctx, c, evalCaseListResponse{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}

// CreateEvalCase 处理创建评测用例的请求。
// 请求：需管理员权限，路径参数 dataset_id，请求体为 createEvalCaseRequest（case_key 和 query 必填）；
// 调用 evalDatasetService.CreateCase 创建，返回 EvalCase 域对象。
func CreateEvalCase(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	datasetID, err := parseDatasetIDParam(c)
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}

	var req createEvalCaseRequest
	if err := c.BindAndValidate(&req); err != nil {
		response.BadRequest(ctx, c, "invalid request: "+err.Error())
		return
	}

	evalCase, err := evalDatasetService.CreateCase(ctx, application.CreateCaseRequest{
		DatasetID:       datasetID,
		CaseKey:         req.CaseKey,
		Query:           req.Query,
		TopK:            req.TopK,
		RelevantIDs:     req.RelevantIDs,
		CitationTargets: req.CitationTargets,
		QueryType:       req.QueryType,
		Tags:            req.Tags,
		KBIDs:           req.KBIDs,
		Collection:      req.Collection,
		Notes:           req.Notes,
	})
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}

	response.Success(ctx, c, evalCase)
}

func ImportEvalCases(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	datasetID, err := parseDatasetIDParam(c)
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}
	if _, err := mustEvalDatasetExist(ctx, datasetID); err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}

	importedCases, err := readEvalCaseImportPayload(c)
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}

	result, err := evalDatasetService.ImportCases(ctx, datasetID, importedCases)
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}

	response.Success(ctx, c, interfaces.ConvertImportResult(result))
}

// ExportEvalCases 处理导出评测用例的请求。
// 请求：需管理员权限，路径参数 dataset_id；调用 evalDatasetService.ExportCases 导出，
// 以 JSON 文件下载形式返回（Content-Disposition: attachment）。
func ExportEvalCases(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	datasetID, err := parseDatasetIDParam(c)
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}
	dataset, err := mustEvalDatasetExist(ctx, datasetID)
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}

	exported, err := evalDatasetService.ExportCases(ctx, datasetID)
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}

	fileName := sanitizeEvalDatasetFileName(dataset.Name)
	if fileName == "" {
		fileName = fmt.Sprintf("eval-dataset-%d", dataset.ID)
	}
	c.Header("Content-Type", "application/json; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s.json\"", fileName))
	c.JSON(consts.StatusOK, exported)
}

// ValidateEvalDataset 处理校验评测数据集的请求。
// 请求：需管理员权限，路径参数 dataset_id；调用 evalDatasetService.ValidateDataset 校验数据完整性，
// 返回校验结果。
func ValidateEvalDataset(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	datasetID, err := parseDatasetIDParam(c)
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}
	if _, err := mustEvalDatasetExist(ctx, datasetID); err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}

	result, err := evalDatasetService.ValidateDataset(ctx, datasetID)
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}

	response.Success(ctx, c, interfaces.ConvertValidationResult(result))
}

// mustEvalDatasetExist 校验数据集存在并返回 domain 实体。
func mustEvalDatasetExist(ctx context.Context, datasetID uint64) (*domain.EvalDataset, error) {
	dataset, err := evalDatasetService.GetDataset(ctx, datasetID)
	if err != nil {
		return nil, err
	}
	return dataset, nil
}

func parseDatasetIDParam(c *app.RequestContext) (uint64, error) {
	return parseUint64(strings.TrimSpace(c.Param("dataset_id")), "dataset_id")
}

func readEvalCaseImportPayload(c *app.RequestContext) ([]domain.DatasetCase, error) {
	if fileHeader, err := c.FormFile("file"); err == nil && fileHeader != nil {
		content, readErr := readMultipartFile(fileHeader)
		if readErr != nil {
			return nil, readErr
		}
		return decodeEvalCaseImportPayload(content)
	}

	body := c.GetRequest().Body()
	if len(body) == 0 {
		return nil, fmt.Errorf("request body is empty")
	}
	return decodeEvalCaseImportPayload(body)
}

func decodeEvalCaseImportPayload(content []byte) ([]domain.DatasetCase, error) {
	trimmed := strings.TrimSpace(string(content))
	if trimmed == "" {
		return nil, fmt.Errorf("request body is empty")
	}

	var items []domain.DatasetCase
	if err := json.Unmarshal([]byte(trimmed), &items); err == nil {
		return items, nil
	}

	var bundle domain.DatasetBundle
	if err := json.Unmarshal([]byte(trimmed), &bundle); err != nil {
		return nil, fmt.Errorf("invalid import JSON: %w", err)
	}
	return bundle.Cases, nil
}

func readMultipartFile(fileHeader *multipart.FileHeader) ([]byte, error) {
	file, err := fileHeader.Open()
	if err != nil {
		return nil, fmt.Errorf("failed to open import file: %w", err)
	}
	defer file.Close()

	content, err := io.ReadAll(file)
	if err != nil {
		return nil, fmt.Errorf("failed to read import file: %w", err)
	}
	return content, nil
}

func sanitizeEvalDatasetFileName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	name = strings.ReplaceAll(name, " ", "-")
	name = strings.ReplaceAll(name, "/", "-")
	name = strings.ReplaceAll(name, "\\", "-")
	name = strings.ReplaceAll(name, "\"", "")
	return name
}

// 确保 bytes 包被使用（readEvalCaseImportPayload 中可能间接使用）。
var _ = bytes.NewBuffer
