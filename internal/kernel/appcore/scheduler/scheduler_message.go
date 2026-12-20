package scheduler

import (
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func SchedulerCompletionMessage(prefix, dnsStatus, githubStatus string) string {
	base := ""
	if strings.TrimSpace(prefix) != "" {
		base = strings.TrimSpace(prefix) + " "
	}
	switch githubStatus {
	case "completed":
		switch dnsStatus {
		case "completed":
			return base + i18n.Text("定时测速、DNS 推送与 GitHub 导出流程已完成。", "Scheduled speed test, DNS push, and GitHub export completed.")
		case "half_success":
			return base + i18n.Text("定时测速与 GitHub 导出流程已完成，DNS 推送半成功。", "Scheduled speed test and GitHub export completed; DNS push partially succeeded.")
		case "partial":
			return base + i18n.Text("定时测速与 GitHub 导出流程已完成，DNS 推送部分完成。", "Scheduled speed test and GitHub export completed; DNS push partially completed.")
		case "failed":
			return base + i18n.Text("定时测速与 GitHub 导出流程已完成，DNS 推送失败。", "Scheduled speed test and GitHub export completed; DNS push failed.")
		case "skipped":
			return base + i18n.Text("定时测速与 GitHub 导出流程已完成，DNS 推送已跳过。", "Scheduled speed test and GitHub export completed; DNS push skipped.")
		default:
			return base + i18n.Text("定时测速与 GitHub 导出流程已完成。", "Scheduled speed test and GitHub export completed.")
		}
	case "half_success":
		switch dnsStatus {
		case "completed":
			return base + i18n.Text("定时测速与 DNS 推送流程已完成，GitHub 导出半成功。", "Scheduled speed test and DNS push completed; GitHub export partially succeeded.")
		case "half_success":
			return base + i18n.Text("定时测速已完成，DNS 推送与 GitHub 导出半成功。", "Scheduled speed test completed; DNS push and GitHub export partially succeeded.")
		case "partial":
			return base + i18n.Text("定时测速已完成，DNS 推送部分完成，GitHub 导出半成功。", "Scheduled speed test completed; DNS push partially completed and GitHub export partially succeeded.")
		case "failed":
			return base + i18n.Text("定时测速已完成，DNS 推送失败，GitHub 导出半成功。", "Scheduled speed test completed; DNS push failed and GitHub export partially succeeded.")
		case "skipped":
			return base + i18n.Text("定时测速已完成，DNS 推送已跳过，GitHub 导出半成功。", "Scheduled speed test completed; DNS push skipped and GitHub export partially succeeded.")
		default:
			return base + i18n.Text("定时测速已完成，GitHub 导出半成功。", "Scheduled speed test completed; GitHub export partially succeeded.")
		}
	case "failed":
		switch dnsStatus {
		case "completed":
			return base + i18n.Text("定时测速与 DNS 推送流程已完成，GitHub 导出失败。", "Scheduled speed test and DNS push completed; GitHub export failed.")
		case "half_success":
			return base + i18n.Text("定时测速流程已完成，DNS 推送半成功，GitHub 导出失败。", "Scheduled speed test completed; DNS push partially succeeded and GitHub export failed.")
		case "partial":
			return base + i18n.Text("定时测速流程已完成，DNS 推送部分完成，GitHub 导出失败。", "Scheduled speed test completed; DNS push partially completed and GitHub export failed.")
		case "failed":
			return base + i18n.Text("定时测速流程已完成，DNS 推送与 GitHub 导出失败。", "Scheduled speed test completed; DNS push and GitHub export failed.")
		case "skipped":
			return base + i18n.Text("定时测速流程已完成，DNS 推送已跳过，GitHub 导出失败。", "Scheduled speed test completed; DNS push skipped and GitHub export failed.")
		default:
			return base + i18n.Text("定时测速流程已完成，GitHub 导出失败。", "Scheduled speed test completed; GitHub export failed.")
		}
	case "skipped":
		switch dnsStatus {
		case "completed":
			return base + i18n.Text("定时测速与 DNS 推送流程已完成，GitHub 导出已跳过。", "Scheduled speed test and DNS push completed; GitHub export skipped.")
		case "half_success":
			return base + i18n.Text("定时测速流程已完成，DNS 推送半成功，GitHub 导出已跳过。", "Scheduled speed test completed; DNS push partially succeeded and GitHub export skipped.")
		case "partial":
			return base + i18n.Text("定时测速流程已完成，DNS 推送部分完成，GitHub 导出已跳过。", "Scheduled speed test completed; DNS push partially completed and GitHub export skipped.")
		case "failed":
			return base + i18n.Text("定时测速流程已完成，DNS 推送失败，GitHub 导出已跳过。", "Scheduled speed test completed; DNS push failed and GitHub export skipped.")
		case "skipped":
			return base + i18n.Text("定时测速流程已完成，DNS 推送与 GitHub 导出已跳过。", "Scheduled speed test completed; DNS push and GitHub export skipped.")
		default:
			return base + i18n.Text("定时测速流程已完成，GitHub 导出已跳过。", "Scheduled speed test completed; GitHub export skipped.")
		}
	default:
		switch dnsStatus {
		case "completed":
			return base + i18n.Text("定时测速与 DNS 推送流程已完成。", "Scheduled speed test and DNS push completed.")
		case "half_success":
			return base + i18n.Text("定时测速流程已完成，DNS 推送半成功。", "Scheduled speed test completed; DNS push partially succeeded.")
		case "partial":
			return base + i18n.Text("定时测速流程已完成，DNS 推送部分完成。", "Scheduled speed test completed; DNS push partially completed.")
		case "failed":
			return base + i18n.Text("定时测速流程已完成，DNS 推送失败。", "Scheduled speed test completed; DNS push failed.")
		default:
			return base + i18n.Text("定时测速流程已完成。", "Scheduled speed test completed.")
		}
	}
}

func ShouldOverwriteSchedulerDNSMessage(dnsStatus, githubStatus string, autoDNSPush, autoGitHubExport bool) bool {
	if !autoDNSPush || (dnsStatus != "failed" && dnsStatus != "partial" && dnsStatus != "half_success") {
		return true
	}
	return autoGitHubExport && githubStatus == "failed"
}

func schedulerString(value any, fallback string) string {
	text, ok := value.(string)
	if !ok || strings.TrimSpace(text) == "" {
		return fallback
	}
	return strings.TrimSpace(text)
}

func schedulerStringSlice(value any, fallback []string) []string {
	values := make([]string, 0)
	switch typed := value.(type) {
	case []string:
		for _, item := range typed {
			values = append(values, splitSchedulerList(item)...)
		}
	case []any:
		for _, item := range typed {
			if text, ok := item.(string); ok {
				values = append(values, splitSchedulerList(text)...)
			}
		}
	case string:
		values = append(values, splitSchedulerList(typed)...)
	}
	if len(values) == 0 && value == nil {
		return append([]string(nil), fallback...)
	}
	return values
}

func splitSchedulerList(value string) []string {
	fields := strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ';' || r == '，' || r == '；' || r == '、' || r == '\n' || r == '\r' || r == '\t' || r == ' '
	})
	result := make([]string, 0, len(fields))
	for _, field := range fields {
		if text := strings.TrimSpace(field); text != "" {
			result = append(result, text)
		}
	}
	return result
}
