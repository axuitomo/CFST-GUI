package notify

import (
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func telegramNotificationTestReceiptText(receipt telegramNotificationTestReceipt) string {
	labels := make([]string, 0, len(receipt.Purposes))
	for _, purpose := range receipt.Purposes {
		labels = append(labels, telegramNotificationTestPurposeLabel(purpose))
	}
	return strings.Join([]string{
		i18n.Text("CFST Telegram 通知测试", "CFST Telegram Notification Test"),
		i18n.Text("状态：Telegram 通知渠道可用。", "Status: Telegram notification channel is ready."),
		i18n.Text("用途：", "Purposes: ") + strings.Join(labels, i18n.Text("、", ", ")),
	}, "\n")
}

func telegramNotificationTestPurposeLabel(purpose string) string {
	switch purpose {
	case "topn":
		return i18n.Text("Top N 列表", "Top N List")
	default:
		return i18n.Text("上传结论", "Upload Summary")
	}
}

func telegramNotificationChatIDsForMode(cfg TelegramNotificationConfig, mode string) []string {
	switch normalizeTelegramRecipientMode(mode) {
	case TelegramNotificationRecipientPersonal:
		return dedupeTelegramChatIDs([]string{cfg.PersonalChatID})
	case TelegramNotificationRecipientBoth:
		return dedupeTelegramChatIDs([]string{cfg.ChatID, cfg.PersonalChatID})
	default:
		return dedupeTelegramChatIDs([]string{cfg.ChatID})
	}
}

func dedupeTelegramChatIDs(chatIDs []string) []string {
	if len(chatIDs) == 0 {
		return nil
	}
	result := make([]string, 0, len(chatIDs))
	seen := make(map[string]struct{}, len(chatIDs))
	for _, chatID := range chatIDs {
		chatID = strings.TrimSpace(chatID)
		if chatID == "" {
			continue
		}
		if _, exists := seen[chatID]; exists {
			continue
		}
		seen[chatID] = struct{}{}
		result = append(result, chatID)
	}
	return result
}
