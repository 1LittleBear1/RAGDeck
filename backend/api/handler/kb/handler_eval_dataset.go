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

type createEvalDatasetRequest struct {
	Name                string `json:"name" vd:"len($)>0"`
	Description         string `json:"description"`
	CoverageDescription string `json:"coverage_description"`
	Purpose             string `json:"purpose"`
	KBID                uint64 `json:"kb_id"`
}

type createEvalCaseRequest struct {
	CaseKey         string                  `json:"case_key" vd:"len($)>0"`
	Query           string                  `json:"query" vd:"len($)>0"`
	TopK            int                     `json:"top_k"`
	RelevantIDs     []string                `json:"relevant_ids"`
	CitationTargets []domain.CitationTarget `json:"citation_targets"`
	QueryType       string                  `json:"query_type"`
	Tags            []string                `json:"tags"`
	KBIDs           []uint64                `json:"kb_ids"`
	Collection      string                  `json:"collection"`
	Notes           string                  `json:"notes"`
}

type evalDatasetListResponse struct {
	Items    []*domain.EvalDataset `json:"items"`
	Total    int64                 `json:"total"`
	Page     int                   `json:"page"`
	PageSize int                   `json:"page_size"`
}

type evalCaseListResponse struct {
	Items    []*domain.EvalCase `json:"items"`
	Total    int64              `json:"total"`
	Page     int                `json:"page"`
	PageSize int                `json:"page_size"`
}

func ListEvalDatasets(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	page, pageSize := getPagination(c)
	filter := domain.EvalDatasetFilter{
		TenantID: func() *uint64 { value := getCurrentTenantID(c); return &value }(),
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
		TenantID:            getCurrentTenantID(c),
		Name:                req.Name,
		Description:         req.Description,
		CoverageDescription: req.CoverageDescription,
		Purpose:             req.Purpose,
		KBID:                req.KBID,
		CreatedBy:           middleware.GetUserID(c),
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
