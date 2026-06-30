package parserprovider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"interview-agents/internal/documentparser"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func TestDoclingClientParseUploadsFileAndNormalizesMarkdown(t *testing.T) {
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.Method != http.MethodPost {
				t.Fatalf("method = %s", req.Method)
			}
			if req.URL.String() != "http://docling:5001/v1/convert/file" {
				t.Fatalf("url = %s", req.URL.String())
			}
			if !strings.HasPrefix(req.Header.Get("Content-Type"), "multipart/form-data;") {
				t.Fatalf("Content-Type = %q", req.Header.Get("Content-Type"))
			}
			if err := req.ParseMultipartForm(1 << 20); err != nil {
				t.Fatalf("ParseMultipartForm: %v", err)
			}
			if got := req.FormValue("to_formats"); got != "md" {
				t.Fatalf("to_formats = %q", got)
			}
			file, header, err := req.FormFile("files")
			if err != nil {
				t.Fatalf("FormFile(files): %v", err)
			}
			defer file.Close()
			content, err := io.ReadAll(file)
			if err != nil {
				t.Fatalf("ReadAll(file): %v", err)
			}
			if header.Filename != "guide.pdf" {
				t.Fatalf("filename = %q", header.Filename)
			}
			if string(content) != "%PDF" {
				t.Fatalf("content = %q", string(content))
			}

			body := `{"status":"success","document":{"filename":"guide.pdf","md_content":"# Guide\n\nHello"}}`
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(body)),
			}, nil
		}),
	}
	adapter := NewDoclingClient(DoclingConfig{
		BaseURL: "http://docling:5001",
		Timeout: 2 * time.Second,
		Client:  client,
	})

	doc, err := adapter.Parse(context.Background(), ParseRequest{
		FileName: "guide.pdf",
		FileType: "pdf",
		Content:  []byte("%PDF"),
	})
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if doc.ContentMarkdown != "# Guide\n\nHello" {
		t.Fatalf("ContentMarkdown = %q", doc.ContentMarkdown)
	}
	if doc.Source.FileName != "guide.pdf" || doc.Source.FileType != "pdf" {
		t.Fatalf("Source = %+v", doc.Source)
	}
	if doc.Extractor.Provider != "docling" {
		t.Fatalf("Extractor.Provider = %q", doc.Extractor.Provider)
	}
}

func TestDoclingClientParseExtractsMarkdownTables(t *testing.T) {
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			body := `{"status":"success","document":{"filename":"billing.pdf","md_content":"## 计费规则\n\n| **项目** | **按量付费** | **包年包月** |\n|----|----|----|\n| **计费公式** | 计算规格费用 = 服务时长（小时） × 规格单价（元/小时） | 计算规格费用 = 购买时长（月） × 规格单价（元/月） |"}}`
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(body)),
			}, nil
		}),
	}
	adapter := NewDoclingClient(DoclingConfig{
		BaseURL: "http://docling:5001",
		Timeout: 2 * time.Second,
		Client:  client,
	})

	doc, err := adapter.Parse(context.Background(), ParseRequest{
		FileName: "billing.pdf",
		FileType: "pdf",
		Content:  []byte("%PDF"),
	})
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if !strings.Contains(doc.ContentMarkdown, "| 项目 | 按量付费 | 包年包月 |") {
		t.Fatalf("expected canonical table header, got %q", doc.ContentMarkdown)
	}
	if len(doc.Tables) != 1 {
		t.Fatalf("expected one table, got %d", len(doc.Tables))
	}
	table := doc.Tables[0]
	if got := table.Rows[0].Cells[0].Text; got != "项目" {
		t.Fatalf("first header cell = %q", got)
	}
	if got := table.Rows[1].Cells[0].Text; got != "计费公式" {
		t.Fatalf("first data cell = %q", got)
	}
	if table.MarkdownStart <= 0 || table.MarkdownEnd > len(doc.ContentMarkdown) {
		t.Fatalf("invalid markdown range %d-%d for content length %d", table.MarkdownStart, table.MarkdownEnd, len(doc.ContentMarkdown))
	}
}

func TestDoclingClientParseRestoresHTMLLeadInBeforeFirstHeading(t *testing.T) {
	sourceHTML := `<html><body><div>` +
		`<p style="margin-bottom:24pt; font-size:20pt"><span style="font-weight:bold">云消息队列 RocketMQ 版 — 消息收发计算规格计费说明</span></p>` +
		`<p style="margin-bottom:12pt"><span>包年包月或按量付费计费方式下，消息收发计算规格为云消息队列 RocketMQ 版的必选计费项，云消息队列 RocketMQ 版根据消息收发TPS上限提供不同的计算规格，并按照规格大小和购买时长计算费用。</span></p>` +
		`<h1><span>1. </span><span>计算规格说明</span></h1>` +
		`<p>正文</p>` +
		`</div></body></html>`
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			body := `{"status":"success","document":{"filename":"billing.html","md_content":"# 1. 计算规格说明\n\n正文"}}`
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(body)),
			}, nil
		}),
	}
	adapter := NewDoclingClient(DoclingConfig{
		BaseURL: "http://docling:5001",
		Timeout: 2 * time.Second,
		Client:  client,
	})

	doc, err := adapter.Parse(context.Background(), ParseRequest{
		FileName: "billing.html",
		FileType: "html",
		Content:  []byte(sourceHTML),
	})
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if !strings.Contains(doc.ContentMarkdown, "必选计费项") {
		t.Fatalf("HTML lead-in paragraph missing from normalized markdown:\n%s", doc.ContentMarkdown)
	}
	if !strings.HasPrefix(doc.ContentMarkdown, "**云消息队列 RocketMQ 版") {
		t.Fatalf("HTML styled title should be restored before first heading, got:\n%s", doc.ContentMarkdown)
	}
	if strings.Index(doc.ContentMarkdown, "必选计费项") > strings.Index(doc.ContentMarkdown, "# 1. 计算规格说明") {
		t.Fatalf("HTML lead-in should appear before first heading, got:\n%s", doc.ContentMarkdown)
	}
}

func TestDoclingClientParseForwardsDoclingOptions(t *testing.T) {
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if err := req.ParseMultipartForm(1 << 20); err != nil {
				t.Fatalf("ParseMultipartForm: %v", err)
			}
			if got := req.FormValue("pdf_backend"); got != "pypdfium2" {
				t.Fatalf("pdf_backend = %q, want pypdfium2", got)
			}
			if got := req.FormValue("table_mode"); got != "fast" {
				t.Fatalf("table_mode = %q, want fast", got)
			}
			body := `{"status":"success","document":{"filename":"billing.pdf","md_content":"## 1.3 消息收发TPS计算规则\n\nok"}}`
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(body)),
			}, nil
		}),
	}
	adapter := NewDoclingClient(DoclingConfig{
		BaseURL: "http://docling:5001",
		Timeout: 2 * time.Second,
		Client:  client,
	})

	_, err := adapter.Parse(context.Background(), ParseRequest{
		FileName: "billing.pdf",
		FileType: "pdf",
		Content:  []byte("%PDF"),
		Options: map[string]interface{}{
			"pdf_backend": "pypdfium2",
			"table_mode":  "fast",
		},
	})
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
}

func TestDoclingClientParseExtractsStructuredJSONTables(t *testing.T) {
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if err := req.ParseMultipartForm(1 << 20); err != nil {
				t.Fatalf("ParseMultipartForm: %v", err)
			}
			formats := req.MultipartForm.Value["to_formats"]
			if len(formats) != 2 || formats[0] != "md" || formats[1] != "json" {
				t.Fatalf("to_formats = %v", formats)
			}
			body := `{
				"status": "success",
				"document": {
					"filename": "billing.pdf",
					"md_content": "## 计费规则\n\n项目 按量付费 包年包月\n计费公式 计算规格费用 = 实例购买后的服务时长（小时） × 规格单价（元/小时） 计算规格费用 = 购买时长（月） × 规格单价（元/月）",
					"json_content": {
						"tables": [
							{
								"self_ref": "#/tables/0",
								"prov": [{"page_no": 2}],
								"data": {
									"num_rows": 2,
									"num_cols": 3,
									"table_cells": [
										{"text": "项目", "start_row_offset_idx": 0, "end_row_offset_idx": 1, "start_col_offset_idx": 0, "end_col_offset_idx": 1, "column_header": true},
										{"text": "按量付费", "start_row_offset_idx": 0, "end_row_offset_idx": 1, "start_col_offset_idx": 1, "end_col_offset_idx": 2, "column_header": true},
										{"text": "包年包月", "start_row_offset_idx": 0, "end_row_offset_idx": 1, "start_col_offset_idx": 2, "end_col_offset_idx": 3, "column_header": true},
										{"text": "计费公式", "start_row_offset_idx": 1, "end_row_offset_idx": 2, "start_col_offset_idx": 0, "end_col_offset_idx": 1},
										{"text": "计算规格费用 = 实例购买后的服务时长（小时） × 规格单价（元/小时）", "start_row_offset_idx": 1, "end_row_offset_idx": 2, "start_col_offset_idx": 1, "end_col_offset_idx": 2},
										{"text": "计算规格费用 = 购买时长（月） × 规格单价（元/月）", "start_row_offset_idx": 1, "end_row_offset_idx": 2, "start_col_offset_idx": 2, "end_col_offset_idx": 3}
									]
								}
							}
						]
					}
				}
			}`
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(body)),
			}, nil
		}),
	}
	adapter := NewDoclingClient(DoclingConfig{
		BaseURL: "http://docling:5001",
		Timeout: 2 * time.Second,
		Client:  client,
	})

	doc, err := adapter.Parse(context.Background(), ParseRequest{
		FileName: "billing.pdf",
		FileType: "pdf",
		Content:  []byte("%PDF"),
	})
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if len(doc.Tables) != 1 {
		t.Fatalf("expected one structured table, got %d", len(doc.Tables))
	}
	table := doc.Tables[0]
	if table.Page != 2 {
		t.Fatalf("table page = %d", table.Page)
	}
	if got := table.Rows[0].Cells[0].Text; got != "项目" {
		t.Fatalf("first header cell = %q", got)
	}
	if got := table.Rows[1].Cells[1].Text; got != "计算规格费用 = 实例购买后的服务时长（小时） × 规格单价（元/小时）" {
		t.Fatalf("pay-as-you-go cell = %q", got)
	}
	if !strings.Contains(doc.ContentMarkdown, "| 项目 | 按量付费 | 包年包月 |") {
		t.Fatalf("expected structured table markdown to be appended, got %q", doc.ContentMarkdown)
	}
	if table.MarkdownStart <= 0 || table.MarkdownEnd > len(doc.ContentMarkdown) {
		t.Fatalf("invalid markdown range %d-%d for content length %d", table.MarkdownStart, table.MarkdownEnd, len(doc.ContentMarkdown))
	}
}

func TestDoclingClientParseExtendsFragmentedPDFTableSpan(t *testing.T) {
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			body := `{
				"status": "success",
				"document": {
					"filename": "billing.pdf",
					"md_content": "## 2. 计费规则\n\n| 项目 | 按量付费 | 包年包月 |\n| --- | --- | --- |\n| 计费公式 | 计算规格费用 = 服务时长（小时） × 规格单价（元/小时） | 计算规格费用 = 购买时长（月） × 规格单价（元/月） |\n\n### 计费周期 按小时计费\n\n当前计费周期内，若实例的服务时间不足 1 小时按照 1 小时计算。\n\n例如，实例购买时间为 10 点 30 分，则 10 点到 11 点这一计费周期内，计算规格费用为 1 小时 × 规格单价，而非 0.5 小时 × 规格单价。\n\n## 3. 常见问题\n\n实例购买后立即开始计费。"
				}
			}`
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(body)),
			}, nil
		}),
	}
	adapter := NewDoclingClient(DoclingConfig{
		BaseURL: "http://docling:5001",
		Timeout: 2 * time.Second,
		Client:  client,
	})

	doc, err := adapter.Parse(context.Background(), ParseRequest{
		FileName: "billing.pdf",
		FileType: "pdf",
		Content:  []byte("%PDF"),
	})
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if len(doc.Tables) != 1 {
		t.Fatalf("expected one table, got %d", len(doc.Tables))
	}
	table := doc.Tables[0]
	tableContent := doc.ContentMarkdown[table.MarkdownStart:table.MarkdownEnd]
	if !strings.Contains(tableContent, "10 点 30 分") {
		t.Fatalf("expected table span to include fragmented billing-cycle row, got %q", tableContent)
	}
	if strings.Contains(tableContent, "## 3. 常见问题") {
		t.Fatalf("table span should stop before next numbered section, got %q", tableContent)
	}
}

func TestDoclingClientParseDoesNotExtendPDFTableSpanIntoUnrelatedUnnumberedSection(t *testing.T) {
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			body := `{
				"status": "success",
				"document": {
					"filename": "billing.pdf",
					"md_content": "## 2. 计费规则\n\n| 项目 | 按量付费 |\n| --- | --- |\n| 计费公式 | 计算规格费用 = 服务时长 × 规格单价 |\n\n## 注意事项\n\n请确保账号余额充足。\n\n上传资料前请阅读开通说明。\n\n## 3. 下一章\n\n后续正文。"
				}
			}`
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(body)),
			}, nil
		}),
	}
	adapter := NewDoclingClient(DoclingConfig{
		BaseURL: "http://docling:5001",
		Timeout: 2 * time.Second,
		Client:  client,
	})

	doc, err := adapter.Parse(context.Background(), ParseRequest{
		FileName: "billing.pdf",
		FileType: "pdf",
		Content:  []byte("%PDF"),
	})
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if len(doc.Tables) != 1 {
		t.Fatalf("expected one table, got %d", len(doc.Tables))
	}
	table := doc.Tables[0]
	tableContent := doc.ContentMarkdown[table.MarkdownStart:table.MarkdownEnd]
	if strings.Contains(tableContent, "注意事项") || strings.Contains(tableContent, "账号余额") {
		t.Fatalf("table span should not include unrelated unnumbered section, got %q", tableContent)
	}
}

func TestDoclingClientParseStopsFragmentedPDFTableSpanBeforeNextUnnumberedSection(t *testing.T) {
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			body := `{
				"status": "success",
				"document": {
					"filename": "billing.pdf",
					"md_content": "## 2. 计费规则\n\n| 项目 | 按量付费 |\n| --- | --- |\n| 计费公式 | 计算规格费用 = 服务时长 × 规格单价 |\n\n### 计费周期 按小时计费\n\n例如，当前计费周期内计算规格费用为 1 小时 × 规格单价。\n\n## 注意事项\n\n规格单价可能在普通说明里再次出现，但这里不是表格续接内容。\n\n## 3. 下一章\n\n后续正文。"
				}
			}`
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(body)),
			}, nil
		}),
	}
	adapter := NewDoclingClient(DoclingConfig{
		BaseURL: "http://docling:5001",
		Timeout: 2 * time.Second,
		Client:  client,
	})

	doc, err := adapter.Parse(context.Background(), ParseRequest{
		FileName: "billing.pdf",
		FileType: "pdf",
		Content:  []byte("%PDF"),
	})
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if len(doc.Tables) != 1 {
		t.Fatalf("expected one table, got %d", len(doc.Tables))
	}
	table := doc.Tables[0]
	tableContent := doc.ContentMarkdown[table.MarkdownStart:table.MarkdownEnd]
	if !strings.Contains(tableContent, "当前计费周期") {
		t.Fatalf("expected table span to include first continuation block, got %q", tableContent)
	}
	if strings.Contains(tableContent, "注意事项") || strings.Contains(tableContent, "普通说明") {
		t.Fatalf("table span should stop before the next unnumbered section, got %q", tableContent)
	}
}

func TestDoclingClientParseDoesNotExtendPDFTableSpanIntoSameLevelUnnumberedHeading(t *testing.T) {
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			body := `{
				"status": "success",
				"document": {
					"filename": "billing.pdf",
					"md_content": "## 2. 计费规则\n\n| 项目 | 按量付费 |\n| --- | --- |\n| 计费公式 | 计算规格费用 = 服务时长 × 规格单价 |\n\n## 使用方式\n\n调用接口时仍会提到计算规格费用，但这里已经是同级新章节。"
				}
			}`
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(body)),
			}, nil
		}),
	}
	adapter := NewDoclingClient(DoclingConfig{
		BaseURL: "http://docling:5001",
		Timeout: 2 * time.Second,
		Client:  client,
	})

	doc, err := adapter.Parse(context.Background(), ParseRequest{
		FileName: "billing.pdf",
		FileType: "pdf",
		Content:  []byte("%PDF"),
	})
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if len(doc.Tables) != 1 {
		t.Fatalf("expected one table, got %d", len(doc.Tables))
	}
	table := doc.Tables[0]
	tableContent := doc.ContentMarkdown[table.MarkdownStart:table.MarkdownEnd]
	if strings.Contains(tableContent, "使用方式") || strings.Contains(tableContent, "同级新章节") {
		t.Fatalf("table span should stop before same-level unnumbered heading, got %q", tableContent)
	}
}

func TestDoclingFragmentedTableExtensionRequiresASCIIKeywordBoundary(t *testing.T) {
	content := "\n\n## Notes\n\nThe xa1by identifier is unrelated prose."
	end := doclingFragmentedTableExtensionEnd(content, 0, 0, len(content), []documentparser.TableRow{
		{Cells: []documentparser.TableCell{{Text: "a1b", IsHeader: true}}},
	})
	if end != 0 {
		t.Fatalf("expected embedded ASCII keyword not to extend table span, got end=%d content=%q", end, content[:end])
	}
}

func TestDoclingTableRowsRejectsOversizedDimensions(t *testing.T) {
	rows, merged := doclingTableRows(map[string]interface{}{
		"data": map[string]interface{}{
			"num_rows": float64(100000),
			"num_cols": float64(2),
			"table_cells": []interface{}{
				map[string]interface{}{
					"text":                 "项目",
					"start_row_offset_idx": float64(0),
					"end_row_offset_idx":   float64(1),
					"start_col_offset_idx": float64(0),
					"end_col_offset_idx":   float64(1),
					"column_header":        true,
				},
			},
		},
	})
	if len(rows) != 0 || merged {
		t.Fatalf("expected oversized table to be discarded, got rows=%d merged=%v", len(rows), merged)
	}
}

func TestDoclingTableRowsDoesNotTreatRowHeaderAsColumnHeader(t *testing.T) {
	rows, _ := doclingTableRows(map[string]interface{}{
		"data": map[string]interface{}{
			"num_rows": float64(2),
			"num_cols": float64(2),
			"table_cells": []interface{}{
				map[string]interface{}{
					"text":                 "地域",
					"start_row_offset_idx": float64(0),
					"end_row_offset_idx":   float64(1),
					"start_col_offset_idx": float64(0),
					"end_col_offset_idx":   float64(1),
					"row_header":           true,
				},
				map[string]interface{}{
					"text":                 "单价",
					"start_row_offset_idx": float64(0),
					"end_row_offset_idx":   float64(1),
					"start_col_offset_idx": float64(1),
					"end_col_offset_idx":   float64(2),
				},
				map[string]interface{}{
					"text":                 "北京",
					"start_row_offset_idx": float64(1),
					"end_row_offset_idx":   float64(2),
					"start_col_offset_idx": float64(0),
					"end_col_offset_idx":   float64(1),
					"row_header":           true,
				},
				map[string]interface{}{
					"text":                 "1.00",
					"start_row_offset_idx": float64(1),
					"end_row_offset_idx":   float64(2),
					"start_col_offset_idx": float64(1),
					"end_col_offset_idx":   float64(2),
				},
			},
		},
	})
	if len(rows) != 2 || len(rows[0].Cells) != 2 {
		t.Fatalf("expected 2x2 rows, got %+v", rows)
	}
	if !rows[0].Cells[0].IsHeader || !rows[0].Cells[1].IsHeader {
		t.Fatalf("expected first row to be promoted as fallback column header, got %+v", rows[0].Cells)
	}
	if rows[1].Cells[0].IsHeader {
		t.Fatalf("row_header should not mark body row cells as column headers, got %+v", rows[1].Cells)
	}
}

func TestParseHandlerReturnsNormalizedDocument(t *testing.T) {
	upstream := &fakeParser{
		doc: &documentparser.NormalizedDocument{
			ContentMarkdown: "# Parsed",
			Source: documentparser.NormalizedSource{
				FileName: "scan.pdf",
				FileType: "pdf",
			},
			Quality:   documentparser.ParseQuality{Status: "ok", Score: 1},
			Extractor: documentparser.ExtractorInfo{Provider: "docling", Version: DoclingAdapterVersion},
		},
	}
	handler := NewParseHandler(upstream)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	fileWriter, err := writer.CreateFormFile("file", "scan.pdf")
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	if _, err := fileWriter.Write([]byte("%PDF")); err != nil {
		t.Fatalf("Write file: %v", err)
	}
	if err := writer.WriteField("file_type", "pdf"); err != nil {
		t.Fatalf("WriteField: %v", err)
	}
	options := `{"pdf_backend":"pypdfium2"}`
	if err := writer.WriteField("options", options); err != nil {
		t.Fatalf("WriteField options: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("Close writer: %v", err)
	}

	req, err := http.NewRequest(http.MethodPost, "/parse", &body)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := &responseRecorder{header: make(http.Header)}

	handler.ServeHTTP(rec, req)

	if rec.status != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.status, rec.body.String())
	}
	var got map[string]interface{}
	if err := json.Unmarshal(rec.body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got["content_markdown"] != "# Parsed" {
		t.Fatalf("content_markdown = %v", got["content_markdown"])
	}
	if upstream.req.FileName != "scan.pdf" || upstream.req.FileType != "pdf" || string(upstream.req.Content) != "%PDF" {
		t.Fatalf("upstream request = %+v", upstream.req)
	}
	if got := upstream.req.Options["pdf_backend"]; got != "pypdfium2" {
		t.Fatalf("upstream pdf_backend option = %v", got)
	}
}

type fakeParser struct {
	req ParseRequest
	doc *documentparser.NormalizedDocument
	err error
}

func (p *fakeParser) Parse(ctx context.Context, req ParseRequest) (*documentparser.NormalizedDocument, error) {
	_ = ctx
	p.req = req
	return p.doc, p.err
}

type responseRecorder struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (r *responseRecorder) Header() http.Header {
	return r.header
}

func (r *responseRecorder) WriteHeader(statusCode int) {
	r.status = statusCode
}

func (r *responseRecorder) Write(data []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.body.Write(data)
}

// decodeProviderError 解析响应体为 ProviderError，便于断言错误分类字段
func decodeProviderError(t *testing.T, body []byte) documentparser.ProviderError {
	t.Helper()
	var got documentparser.ProviderError
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode provider error: %v body=%s", err, body)
	}
	return got
}

// TestParseHandlerRejectsNonPostMethod 验证非 POST 方法直接返回 405
func TestParseHandlerRejectsNonPostMethod(t *testing.T) {
	handler := NewParseHandler(&fakeParser{doc: &documentparser.NormalizedDocument{ContentMarkdown: "ok"}})
	req := httptest.NewRequest(http.MethodGet, "/parse", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
}

// TestParseHandlerHandlesNilParser 验证 parser 未配置时返回 500 且标记为可重试
func TestParseHandlerHandlesNilParser(t *testing.T) {
	handler := NewParseHandler(nil)
	req := newMultipartRequest(t, "scan.pdf", "%PDF", "pdf", "")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	got := decodeProviderError(t, rec.Body.Bytes())
	if got.Code != "parser_unavailable" || !got.Retryable {
		t.Fatalf("provider error = %+v, want parser_unavailable retryable", got)
	}
}

// TestParseHandlerRejectsInvalidMultipart 验证 multipart 解析失败时返回 400 且不可重试
func TestParseHandlerRejectsInvalidMultipart(t *testing.T) {
	handler := NewParseHandler(&fakeParser{doc: &documentparser.NormalizedDocument{ContentMarkdown: "ok"}})
	req := httptest.NewRequest(http.MethodPost, "/parse", strings.NewReader("not multipart"))
	req.Header.Set("Content-Type", "multipart/form-data; boundary=xxx")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	got := decodeProviderError(t, rec.Body.Bytes())
	if got.Code != "invalid_multipart" || got.Retryable {
		t.Fatalf("provider error = %+v, want invalid_multipart non-retryable", got)
	}
}

// TestParseHandlerRejectsMissingFileField 验证缺少 file 字段时返回 400
func TestParseHandlerRejectsMissingFileField(t *testing.T) {
	handler := NewParseHandler(&fakeParser{doc: &documentparser.NormalizedDocument{ContentMarkdown: "ok"}})

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("file_type", "pdf"); err != nil {
		t.Fatalf("WriteField: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/parse", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	got := decodeProviderError(t, rec.Body.Bytes())
	if got.Code != "missing_file" || got.Retryable {
		t.Fatalf("provider error = %+v, want missing_file non-retryable", got)
	}
}

// TestParseHandlerRejectsInvalidOptionsJSON 验证 options JSON 非法时返回 400
func TestParseHandlerRejectsInvalidOptionsJSON(t *testing.T) {
	handler := NewParseHandler(&fakeParser{doc: &documentparser.NormalizedDocument{ContentMarkdown: "ok"}})
	req := newMultipartRequest(t, "scan.pdf", "%PDF", "pdf", "{not-json}")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	got := decodeProviderError(t, rec.Body.Bytes())
	if got.Code != "invalid_options" || got.Retryable {
		t.Fatalf("provider error = %+v, want invalid_options non-retryable", got)
	}
}

// TestParseHandlerMapsRetryableProviderErrorToBadGateway 验证可重试 ProviderError 映射为 502
func TestParseHandlerMapsRetryableProviderErrorToBadGateway(t *testing.T) {
	parserErr := &documentparser.ProviderError{
		Code:      "docling_http_error",
		Message:   "upstream returned 503",
		Stage:     "parse",
		Retryable: true,
	}
	handler := NewParseHandler(&fakeParser{err: parserErr})
	req := newMultipartRequest(t, "scan.pdf", "%PDF", "pdf", "")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502 for retryable provider error", rec.Code)
	}
	got := decodeProviderError(t, rec.Body.Bytes())
	if got.Code != "docling_http_error" || !got.Retryable {
		t.Fatalf("provider error = %+v, want original retryable error preserved", got)
	}
}

// TestParseHandlerMapsNonRetryableProviderErrorToUnprocessable 验证不可重试 ProviderError 映射为 422
func TestParseHandlerMapsNonRetryableProviderErrorToUnprocessable(t *testing.T) {
	parserErr := &documentparser.ProviderError{
		Code:      "empty_file",
		Message:   "source file content is empty",
		Stage:     "parse",
		Retryable: false,
	}
	handler := NewParseHandler(&fakeParser{err: parserErr})
	req := newMultipartRequest(t, "scan.pdf", "%PDF", "pdf", "")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422 for non-retryable provider error", rec.Code)
	}
	got := decodeProviderError(t, rec.Body.Bytes())
	if got.Code != "empty_file" || got.Retryable {
		t.Fatalf("provider error = %+v, want original non-retryable error preserved", got)
	}
}

// TestParseHandlerMapsGenericErrorToBadGateway 验证非 ProviderError 的普通错误映射为 502 且标记可重试
func TestParseHandlerMapsGenericErrorToBadGateway(t *testing.T) {
	handler := NewParseHandler(&fakeParser{err: errors.New("network reset")})
	req := newMultipartRequest(t, "scan.pdf", "%PDF", "pdf", "")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502 for generic parse error", rec.Code)
	}
	got := decodeProviderError(t, rec.Body.Bytes())
	if got.Code != "parse_failed" || !got.Retryable {
		t.Fatalf("provider error = %+v, want parse_failed retryable", got)
	}
	if !strings.Contains(got.Message, "network reset") {
		t.Fatalf("generic error message should be preserved, got %q", got.Message)
	}
}

// multipartBody 构造一个包含 file 字段及可选 file_type/options 字段的 multipart 请求体，并返回对应的 Content-Type
func multipartBody(t *testing.T, fileName, fileContent, fileType, options string) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if fileContent != "" {
		fileWriter, err := writer.CreateFormFile("file", fileName)
		if err != nil {
			t.Fatalf("CreateFormFile: %v", err)
		}
		if _, err := fileWriter.Write([]byte(fileContent)); err != nil {
			t.Fatalf("Write file: %v", err)
		}
	}
	if fileType != "" {
		if err := writer.WriteField("file_type", fileType); err != nil {
			t.Fatalf("WriteField file_type: %v", err)
		}
	}
	if options != "" {
		if err := writer.WriteField("options", options); err != nil {
			t.Fatalf("WriteField options: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("Close writer: %v", err)
	}
	return &body, writer.FormDataContentType()
}

// newMultipartRequest 构造带正确 Content-Type 的 multipart POST 请求
func newMultipartRequest(t *testing.T, fileName, fileContent, fileType, options string) *http.Request {
	t.Helper()
	body, contentType := multipartBody(t, fileName, fileContent, fileType, options)
	req := httptest.NewRequest(http.MethodPost, "/parse", body)
	req.Header.Set("Content-Type", contentType)
	return req
}
