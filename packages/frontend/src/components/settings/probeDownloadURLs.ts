import { DEFAULT_BACKUP_FILE_TEST_URL, DEFAULT_FILE_TEST_URL, DEFAULT_SECONDARY_BACKUP_FILE_TEST_URL } from "../../lib/config/settingsForm";
import { L } from "../../lib/i18n";

export function isValidHTTPProbeURL(raw: string): boolean {
  try {
    const parsed = new URL(raw);
    return (parsed.protocol === "https:" || parsed.protocol === "http:") && Boolean(parsed.host);
  } catch {
    return false;
  }
}

export function downloadURLHintLabel(url: string): string {
  if (url === DEFAULT_FILE_TEST_URL) return L("默认主地址", "Default Primary");
  if (url === DEFAULT_BACKUP_FILE_TEST_URL || url === DEFAULT_SECONDARY_BACKUP_FILE_TEST_URL) return L("默认备用地址", "Default Backup");
  return "";
}
