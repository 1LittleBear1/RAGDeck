package domain

import "fmt"

// QualityIssueStatus 表示质量问题从诊断到关闭的最小状态机。
type QualityIssueStatus string

const (
	QualityIssueOpen          QualityIssueStatus = "open"
	QualityIssueDiagnosed     QualityIssueStatus = "diagnosed"
	QualityIssueSamplePending QualityIssueStatus = "sample_pending"
	QualityIssueSampled       QualityIssueStatus = "sampled"
	QualityIssueRetesting     QualityIssueStatus = "retesting"
	QualityIssueVerified      QualityIssueStatus = "verified"
	QualityIssueClosed        QualityIssueStatus = "closed"
)

var qualityIssueTransitions = map[QualityIssueStatus]map[QualityIssueStatus]bool{
	QualityIssueOpen:          {QualityIssueDiagnosed: true},
	QualityIssueDiagnosed:     {QualityIssueSamplePending: true},
	QualityIssueSamplePending: {QualityIssueSampled: true},
	QualityIssueSampled:       {QualityIssueRetesting: true},
	QualityIssueRetesting:     {QualityIssueVerified: true},
	QualityIssueVerified:      {QualityIssueClosed: true, QualityIssueRetesting: true},
}

// ValidateQualityIssueTransition 校验问题状态是否允许向目标状态流转。
func ValidateQualityIssueTransition(from, to QualityIssueStatus) error {
	if !qualityIssueTransitions[from][to] {
		return fmt.Errorf("quality issue cannot transition from %s to %s", from, to)
	}
	return nil
}
