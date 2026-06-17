package cleaner

import (
	"strings"
	"testing"
)

func TestRedactPhoneNumbers(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		wantCount   int
		wantRedact  []string // substrings that should NOT appear
		wantPresent string   // substring that should appear after redaction
	}{
		{"single", "请联系 13812345678 获取更多信息。", 1, []string{"13812345678"}, "138****5678"},
		{"multiple", "客服 13900001111 投诉 18612349876", 2, []string{"13900001111", "18612349876"}, ""},
		{"none", "普通文本没有手机号。", 0, nil, ""},
		{"code context", "测试数据: 15098765432", 1, []string{"15098765432"}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newPIIRedactor()
			got, report := r.Redact(tt.input)
			if report.PhoneCount != tt.wantCount {
				t.Errorf("PhoneCount = %d, want %d", report.PhoneCount, tt.wantCount)
			}
			for _, s := range tt.wantRedact {
				if strings.Contains(got, s) {
					t.Errorf("raw PII %q should be redacted", s)
				}
			}
			if tt.wantPresent != "" && !strings.Contains(got, tt.wantPresent) {
				t.Errorf("expected %q in output, got %q", tt.wantPresent, got)
			}
			t.Logf("output: %s", got)
		})
	}
}

func TestRedactIDCards(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantCount  int
		wantRedact []string
	}{
		{"single", "身份证号 110101199001011234 请核实。", 1, []string{"110101199001011234"}},
		{"X suffix", "证件号 44010619850315456X", 1, []string{"44010619850315456X"}},
		{"none", "没有身份证信息。", 0, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newPIIRedactor()
			got, report := r.Redact(tt.input)
			if report.IDCardCount != tt.wantCount {
				t.Errorf("IDCardCount = %d, want %d", report.IDCardCount, tt.wantCount)
			}
			for _, s := range tt.wantRedact {
				if strings.Contains(got, s) {
					t.Errorf("raw PII %q should be redacted", s)
				}
			}
			t.Logf("output: %s", got)
		})
	}
}

func TestRedactBankCards(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantCount  int
		wantRedact []string
	}{
		{"16 digit", "卡号 6222021234561234 余额查询。", 1, []string{"6222021234561234"}},
		{"19 digit", "6228480012345678912", 1, []string{"6228480012345678912"}},
		{"idcard then bankcard", "证件号 110101199001011234 卡号 6222021234567890", 1, []string{"6222021234567890"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newPIIRedactor()
			got, report := r.Redact(tt.input)
			if report.BankCardCount != tt.wantCount {
				t.Errorf("BankCardCount = %d, want %d", report.BankCardCount, tt.wantCount)
			}
			for _, s := range tt.wantRedact {
				if strings.Contains(got, s) {
					t.Errorf("raw PII %q should be redacted", s)
				}
			}
			t.Logf("output: %s", got)
		})
	}
}

func TestRedactEmails(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantCount  int
		wantRedact []string
	}{
		{"standard", "联系客服 admin@example.com", 1, []string{"admin@example.com"}},
		{"dots and dashes", "user.name@company-name.co.uk", 1, []string{"user.name@company-name.co.uk"}},
		{"none", "普通文本没有邮箱地址。", 0, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newPIIRedactor()
			got, report := r.Redact(tt.input)
			if report.EmailCount != tt.wantCount {
				t.Errorf("EmailCount = %d, want %d", report.EmailCount, tt.wantCount)
			}
			for _, s := range tt.wantRedact {
				if strings.Contains(got, s) {
					t.Errorf("raw PII %q should be redacted", s)
				}
			}
			t.Logf("output: %s", got)
		})
	}
}

func TestPIIRedactor_FullDocument(t *testing.T) {
	r := newPIIRedactor()

	input := `用户信息登记表

姓名：张三
手机号：13912345678
身份证号：110101199001011234
银行卡号：6222021234567890123
邮箱：zhangsan@example.com

紧急联系人：
手机号：13800001111
姓名：李四`

	got, report := r.Redact(input)

	if report.PhoneCount != 2 {
		t.Errorf("expected 2 phones, got %d", report.PhoneCount)
	}
	if report.IDCardCount != 1 {
		t.Errorf("expected 1 idcard, got %d", report.IDCardCount)
	}
	if report.BankCardCount != 1 {
		t.Errorf("expected 1 bank card, got %d", report.BankCardCount)
	}
	if report.EmailCount != 1 {
		t.Errorf("expected 1 email, got %d", report.EmailCount)
	}
	if report.Total() != 5 {
		t.Errorf("expected 5 total, got %d", report.Total())
	}

	rawPIIs := []string{
		"13912345678", "13800001111",
		"110101199001011234",
		"6222021234567890123",
		"zhangsan@example.com",
	}
	for _, pii := range rawPIIs {
		if strings.Contains(got, pii) {
			t.Errorf("raw PII still present: %s", pii)
		}
	}

	t.Logf("redacted text:\n%s", got)
	t.Logf("report: %+v", report)
}

func TestPIIRedactor_Empty(t *testing.T) {
	r := newPIIRedactor()
	got, report := r.Redact("")
	if got != "" {
		t.Error("empty input should return empty")
	}
	if report.Total() != 0 {
		t.Error("empty input should have zero redactions")
	}
}

func TestPIIRedactor_NoPII(t *testing.T) {
	r := newPIIRedactor()
	input := "这是关于RAG技术的文档，讨论了检索增强生成的原理和应用。中文自然语言处理是AI的重要方向之一。"
	got, report := r.Redact(input)
	if got != input {
		t.Errorf("no-PII text should be unchanged")
	}
	if report.Total() != 0 {
		t.Errorf("expected 0 redactions, got %d", report.Total())
	}
}
