package application

import (
	"fmt"
	"strconv"
	"time"
)

// buildObjectKey 构建存储对象 key。
// 与 handler.buildKnowledgeObjectKey 保持一致：kb_{kbID}_{timestamp}_{safeFileName}。
func buildObjectKey(kbID uint64, fileName string) string {
	safeName := sanitizeFileName(fileName)
	return fmt.Sprintf("kb_%d_%d_%s", kbID, time.Now().UnixNano(), safeName)
}

// sanitizeFileName 清理文件名中的空格。
// 与 handler.buildKnowledgeObjectKey 中的 ReplaceAll 逻辑一致。
func sanitizeFileName(fileName string) string {
	return replaceAll(fileName, " ", "_")
}

// replaceAll 替换字符串中所有匹配项，与 strings.ReplaceAll 一致。
// 独立实现以避免在辅助函数中直接导入 strings（保持文件简洁）。
func replaceAll(s, old, new string) string {
	if old == "" || old == new {
		return s
	}
	result := ""
	for {
		idx := indexOf(s, old)
		if idx < 0 {
			return result + s
		}
		result += s[:idx] + new
		s = s[idx+len(old):]
	}
}

// indexOf 查找子串位置，与 strings.Index 一致。
func indexOf(s, sub string) int {
	if len(sub) == 0 {
		return 0
	}
	if len(s) < len(sub) {
		return -1
	}
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// formatUint64 将 uint64 格式化为字符串。
func formatUint64(v uint64) string {
	return strconv.FormatUint(v, 10)
}

// formatUploadAuditTraceID 构建上传审计 trace ID。
// 与 handler.UploadDocument 中的 fmt.Sprintf("audit-upload-%d-%d", job.ID, doc.ID) 一致。
func formatUploadAuditTraceID(jobID, docID uint64) string {
	return fmt.Sprintf("audit-upload-%d-%d", jobID, docID)
}

// formatUploadAfterData 构建上传审计 after data。
// 与 handler.UploadDocument 中的 fmt.Sprintf(`{"file_name":"%s","job_id":%d}`, doc.FileName, job.ID) 一致。
func formatUploadAfterData(fileName string, jobID uint64) string {
	return fmt.Sprintf(`{"file_name":"%s","job_id":%d}`, fileName, jobID)
}
