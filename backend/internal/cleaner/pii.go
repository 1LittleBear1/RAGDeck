package cleaner

import (
	"regexp"
	"strings"
)

// PIIRedactor 敏感信息脱敏器。
// Stage 3: 使用正则匹配识别并脱敏手机号、身份证、银行卡、邮箱。
type PIIRedactor struct {
	phoneMatcher    *regexp.Regexp
	idCardMatcher   *regexp.Regexp
	bankCardMatcher *regexp.Regexp
	emailMatcher    *regexp.Regexp
}

var defaultPIIRedactor = newPIIRedactor()

func newPIIRedactor() *PIIRedactor {
	return &PIIRedactor{
		phoneMatcher:    regexp.MustCompile(`1[3-9]\d{9}`),
		idCardMatcher:   regexp.MustCompile(`\d{17}[\dXx]`),
		bankCardMatcher: regexp.MustCompile(`\d{16,19}`),
		emailMatcher:    regexp.MustCompile(`[\w.\-]+@[\w\-]+\.\w{2,}`),
	}
}

// Redact 执行完整 PII 脱敏：手机号 → 身份证 → 银行卡 → 邮箱。
// 返回值：脱敏后的文本 + 脱敏统计。
func (r *PIIRedactor) Redact(text string) (string, PIIReport) {
	report := PIIReport{}

	// 顺序很重要：先匹配更长/更具体的模式，避免银行卡匹配到身份证号片段
	cleaned := r.redactPhoneNumbers(text, &report)
	cleaned = r.redactIDCards(cleaned, &report)
	cleaned = r.redactBankCards(cleaned, &report)
	cleaned = r.redactEmails(cleaned, &report)

	return cleaned, report
}

// PIIReport 脱敏统计报告。
type PIIReport struct {
	PhoneCount    int `json:"phone_count"`
	IDCardCount   int `json:"idcard_count"`
	BankCardCount int `json:"bankcard_count"`
	EmailCount    int `json:"email_count"`
}

// Total 返回脱敏总数。
func (r PIIReport) Total() int {
	return r.PhoneCount + r.IDCardCount + r.BankCardCount + r.EmailCount
}

// ---------------------------------------------------------------------------
// 手机号脱敏
// ---------------------------------------------------------------------------

func (r *PIIRedactor) redactPhoneNumbers(text string, report *PIIReport) string {
	// 找所有非重叠匹配位置，检查上下文确保不是长数字串的一部分
	locs := r.phoneMatcher.FindAllStringIndex(text, -1)
	if len(locs) == 0 {
		return text
	}

	count := 0
	var builder strings.Builder
	builder.Grow(len(text))
	lastEnd := 0

	for _, loc := range locs {
		start, end := loc[0], loc[1]
		match := text[start:end]

		// 检查：匹配的前后不能是数字（避免匹配身份证号/银行卡号的片段）
		if start > 0 && isDigit(rune(text[start-1])) {
			builder.WriteString(text[lastEnd:end])
			lastEnd = end
			continue
		}
		if end < len(text) && isDigit(rune(text[end])) {
			builder.WriteString(text[lastEnd:end])
			lastEnd = end
			continue
		}

		count++
		builder.WriteString(text[lastEnd:start])
		builder.WriteString(match[:3] + "****" + match[7:])
		lastEnd = end
	}
	builder.WriteString(text[lastEnd:])

	report.PhoneCount = count
	return builder.String()
}

func isDigit(r rune) bool {
	return r >= '0' && r <= '9'
}

// ---------------------------------------------------------------------------
// 身份证号脱敏
// ---------------------------------------------------------------------------

func (r *PIIRedactor) redactIDCards(text string, report *PIIReport) string {
	locs := r.idCardMatcher.FindAllStringIndex(text, -1)
	if len(locs) == 0 {
		return text
	}

	count := 0
	var builder strings.Builder
	builder.Grow(len(text))
	lastEnd := 0

	for _, loc := range locs {
		start, end := loc[0], loc[1]
		match := text[start:end]

		// 边界检查：前后不能是数字（避免匹配银行卡号片段）
		if start > 0 && isDigit(rune(text[start-1])) {
			builder.WriteString(text[lastEnd:end])
			lastEnd = end
			continue
		}
		if end < len(text) && isDigit(rune(text[end])) {
			builder.WriteString(text[lastEnd:end])
			lastEnd = end
			continue
		}

		count++
		builder.WriteString(text[lastEnd:start])
		builder.WriteString(match[:6] + "********" + match[14:])
		lastEnd = end
	}
	builder.WriteString(text[lastEnd:])

	report.IDCardCount = count
	return builder.String()
}

// ---------------------------------------------------------------------------
// 银行卡号脱敏
// ---------------------------------------------------------------------------

func (r *PIIRedactor) redactBankCards(text string, report *PIIReport) string {
	count := 0
	result := r.bankCardMatcher.ReplaceAllStringFunc(text, func(card string) string {
		// 跳过已被脱敏的（含 * 号）
		if strings.Contains(card, "*") {
			return card
		}
		count++
		n := len(card)
		if n < 8 {
			return card
		}
		maskLen := n - 8
		return card[:4] + strings.Repeat("*", maskLen) + card[n-4:]
	})
	report.BankCardCount = count
	return result
}

// ---------------------------------------------------------------------------
// 邮箱脱敏
// ---------------------------------------------------------------------------

func (r *PIIRedactor) redactEmails(text string, report *PIIReport) string {
	count := 0
	result := r.emailMatcher.ReplaceAllStringFunc(text, func(email string) string {
		count++
		parts := strings.SplitN(email, "@", 2)
		if len(parts) != 2 {
			return email
		}
		username := parts[0]
		if len(username) <= 2 {
			return username + "***@" + parts[1]
		}
		return username[:1] + "***" + username[len(username)-1:] + "@" + parts[1]
	})
	report.EmailCount = count
	return result
}
