package domain

import "testing"

func TestValidateQualityIssueTransition(t *testing.T) {
	if err := ValidateQualityIssueTransition(QualityIssueOpen, QualityIssueDiagnosed); err != nil {
		t.Fatalf("期望合法流转，实际错误：%v", err)
	}
	if err := ValidateQualityIssueTransition(QualityIssueOpen, QualityIssueClosed); err == nil {
		t.Fatal("期望拒绝跳过审核直接关闭")
	}
}
