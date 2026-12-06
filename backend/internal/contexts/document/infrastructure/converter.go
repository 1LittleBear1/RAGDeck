package infrastructure

import (
	"maps"

	"interview-agents/internal/contexts/document/domain"
	"interview-agents/internal/documentparser"

	"github.com/cloudwego/eino/schema"
)

// === NormalizedDocumentView ↔ documentparser.NormalizedDocument 转换 ===

// viewToNormalizedDocument 将领域视图转换为 documentparser.NormalizedDocument
func viewToNormalizedDocument(view domain.NormalizedDocumentView) *documentparser.NormalizedDocument {
	if view.ContentMarkdown == "" && view.Source.FileName == "" {
		return nil
	}
	return &documentparser.NormalizedDocument{
		ContentMarkdown:    view.ContentMarkdown,
		ContentMarkdownRaw: view.ContentMarkdownRaw,
		Source: documentparser.NormalizedSource{
			FileName:   view.Source.FileName,
			FileType:   view.Source.FileType,
			SourcePath: view.Source.SourcePath,
			PageCount:  view.Source.PageCount,
		},
		Blocks:        viewToBlocks(view.Blocks),
		Tables:        viewToTables(view.Tables),
		OmittedImages: viewToOmittedImages(view.OmittedImages),
		Quality: documentparser.ParseQuality{
			Status:   view.Quality.Status,
			Score:    view.Quality.Score,
			Warnings: view.Quality.Warnings,
		},
		Extractor: documentparser.ExtractorInfo{
			Provider: view.Extractor.Provider,
			Version:  view.Extractor.Version,
		},
		Canonicalization: documentparser.CanonicalizationInfo{
			Version:       view.Canonicalization.Version,
			AppliedRules:  view.Canonicalization.AppliedRules,
			Warnings:      view.Canonicalization.Warnings,
			RawSHA1:       view.Canonicalization.RawSHA1,
			CanonicalSHA1: view.Canonicalization.CanonicalSHA1,
		},
	}
}

// normalizedDocumentToView 将 documentparser.NormalizedDocument 转换为领域视图
func normalizedDocumentToView(doc *documentparser.NormalizedDocument) domain.NormalizedDocumentView {
	if doc == nil {
		return domain.NormalizedDocumentView{}
	}
	return domain.NormalizedDocumentView{
		ContentMarkdown:    doc.ContentMarkdown,
		ContentMarkdownRaw: doc.ContentMarkdownRaw,
		Source: domain.NormalizedSourceView{
			FileName:   doc.Source.FileName,
			FileType:   doc.Source.FileType,
			SourcePath: doc.Source.SourcePath,
			PageCount:  doc.Source.PageCount,
		},
		Blocks:        blocksToViews(doc.Blocks),
		Tables:        tablesToViews(doc.Tables),
		OmittedImages: omittedImagesToViews(doc.OmittedImages),
		Quality: domain.ParseQualityView{
			Status:   doc.Quality.Status,
			Score:    doc.Quality.Score,
			Warnings: doc.Quality.Warnings,
		},
		Extractor: domain.ExtractorInfoView{
			Provider: doc.Extractor.Provider,
			Version:  doc.Extractor.Version,
		},
		Canonicalization: domain.CanonicalizationInfoView{
			Version:       doc.Canonicalization.Version,
			AppliedRules:  doc.Canonicalization.AppliedRules,
			Warnings:      doc.Canonicalization.Warnings,
			RawSHA1:       doc.Canonicalization.RawSHA1,
			CanonicalSHA1: doc.Canonicalization.CanonicalSHA1,
		},
	}
}

func viewToBlocks(views []domain.NormalizedBlockView) []documentparser.NormalizedBlock {
	if len(views) == 0 {
		return nil
	}
	blocks := make([]documentparser.NormalizedBlock, len(views))
	for i, v := range views {
		blocks[i] = documentparser.NormalizedBlock{
			ID:            v.ID,
			Type:          v.Type,
			Page:          v.Page,
			Text:          v.Text,
			MarkdownStart: v.MarkdownStart,
			MarkdownEnd:   v.MarkdownEnd,
			BBox:          v.BBox,
			Confidence:    v.Confidence,
			TableID:       v.TableID,
		}
	}
	return blocks
}

func blocksToViews(blocks []documentparser.NormalizedBlock) []domain.NormalizedBlockView {
	if len(blocks) == 0 {
		return nil
	}
	views := make([]domain.NormalizedBlockView, len(blocks))
	for i, b := range blocks {
		views[i] = domain.NormalizedBlockView{
			ID:            b.ID,
			Type:          b.Type,
			Page:          b.Page,
			Text:          b.Text,
			MarkdownStart: b.MarkdownStart,
			MarkdownEnd:   b.MarkdownEnd,
			BBox:          b.BBox,
			Confidence:    b.Confidence,
			TableID:       b.TableID,
		}
	}
	return views
}

func viewToTables(views []domain.NormalizedTableView) []documentparser.NormalizedTable {
	if len(views) == 0 {
		return nil
	}
	tables := make([]documentparser.NormalizedTable, len(views))
	for i, v := range views {
		tables[i] = documentparser.NormalizedTable{
			ID:            v.ID,
			Page:          v.Page,
			MarkdownStart: v.MarkdownStart,
			MarkdownEnd:   v.MarkdownEnd,
			MergedCells:   v.MergedCells,
			Nested:        v.Nested,
			ParentTableID: v.ParentTableID,
			Rows:          viewToRows(v.Rows),
			Quality: documentparser.TableQuality{
				Status:   v.Quality.Status,
				Warnings: v.Quality.Warnings,
			},
		}
	}
	return tables
}

func tablesToViews(tables []documentparser.NormalizedTable) []domain.NormalizedTableView {
	if len(tables) == 0 {
		return nil
	}
	views := make([]domain.NormalizedTableView, len(tables))
	for i, t := range tables {
		views[i] = domain.NormalizedTableView{
			ID:            t.ID,
			Page:          t.Page,
			MarkdownStart: t.MarkdownStart,
			MarkdownEnd:   t.MarkdownEnd,
			MergedCells:   t.MergedCells,
			Nested:        t.Nested,
			ParentTableID: t.ParentTableID,
			Rows:          rowsToViews(t.Rows),
			Quality: domain.TableQualityView{
				Status:   t.Quality.Status,
				Warnings: t.Quality.Warnings,
			},
		}
	}
	return views
}

func viewToRows(views []domain.TableRowView) []documentparser.TableRow {
	if len(views) == 0 {
		return nil
	}
	rows := make([]documentparser.TableRow, len(views))
	for i, v := range views {
		cells := make([]documentparser.TableCell, len(v.Cells))
		for j, c := range v.Cells {
			cells[j] = documentparser.TableCell{
				Text:     c.Text,
				Rowspan:  c.Rowspan,
				Colspan:  c.Colspan,
				IsHeader: c.IsHeader,
			}
		}
		rows[i] = documentparser.TableRow{Cells: cells}
	}
	return rows
}

func rowsToViews(rows []documentparser.TableRow) []domain.TableRowView {
	if len(rows) == 0 {
		return nil
	}
	views := make([]domain.TableRowView, len(rows))
	for i, r := range rows {
		cells := make([]domain.TableCellView, len(r.Cells))
		for j, c := range r.Cells {
			cells[j] = domain.TableCellView{
				Text:     c.Text,
				Rowspan:  c.Rowspan,
				Colspan:  c.Colspan,
				IsHeader: c.IsHeader,
			}
		}
		views[i] = domain.TableRowView{Cells: cells}
	}
	return views
}

func viewToOmittedImages(views []domain.OmittedImageView) []documentparser.OmittedImage {
	if len(views) == 0 {
		return nil
	}
	images := make([]documentparser.OmittedImage, len(views))
	for i, v := range views {
		images[i] = documentparser.OmittedImage{
			Page:   v.Page,
			Reason: v.Reason,
			BBox:   v.BBox,
		}
	}
	return images
}

func omittedImagesToViews(images []documentparser.OmittedImage) []domain.OmittedImageView {
	if len(images) == 0 {
		return nil
	}
	views := make([]domain.OmittedImageView, len(images))
	for i, img := range images {
		views[i] = domain.OmittedImageView{
			Page:   img.Page,
			Reason: img.Reason,
			BBox:   img.BBox,
		}
	}
	return views
}

// === DocumentChunk ↔ schema.Document 转换 ===

// schemaDocsToChunks 将 schema.Document 列表转换为领域切片列表
func schemaDocsToChunks(docs []*schema.Document) []domain.DocumentChunk {
	if len(docs) == 0 {
		return nil
	}
	chunks := make([]domain.DocumentChunk, len(docs))
	for i, doc := range docs {
		if doc == nil {
			continue
		}
		chunks[i] = domain.DocumentChunk{
			ID:       doc.ID,
			Content:  doc.Content,
			Metadata: doc.MetaData,
		}
	}
	return chunks
}

// chunksToSchemaDocs 将领域切片列表转换为 schema.Document 列表
func chunksToSchemaDocs(chunks []domain.DocumentChunk) []*schema.Document {
	if len(chunks) == 0 {
		return nil
	}
	docs := make([]*schema.Document, len(chunks))
	for i := range chunks {
		chunk := &chunks[i]
		docs[i] = &schema.Document{
			ID:       chunk.ID,
			Content:  chunk.Content,
			MetaData: maps.Clone(chunk.Metadata),
		}
	}
	return docs
}
