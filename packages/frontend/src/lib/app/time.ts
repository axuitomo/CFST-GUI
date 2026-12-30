function pad2(value: number) {
  return String(value).padStart(2, "0");
}

export function formatLocalTimeZoneLabel(date = new Date()) {
  const offsetMinutes = -date.getTimezoneOffset();
  const sign = offsetMinutes >= 0 ? "+" : "-";
  const absoluteMinutes = Math.abs(offsetMinutes);
  const hours = Math.floor(absoluteMinutes / 60);
  const minutes = absoluteMinutes % 60;
  return `UTC${sign}${pad2(hours)}:${pad2(minutes)}`;
}

function datePartsLocal(ts: string) {
  if (!ts.trim()) {
    return null;
  }
  const parsed = new Date(ts);
  if (Number.isNaN(parsed.getTime())) {
    return null;
  }
  return {
    date: parsed,
    year: parsed.getFullYear(),
    month: parsed.getMonth() + 1,
    day: parsed.getDate(),
    hours: parsed.getHours(),
    minutes: parsed.getMinutes(),
    seconds: parsed.getSeconds(),
  };
}

interface TimestampFormatOptions {
  includeDate?: boolean;
  includeOffset?: boolean;
  includeSeconds?: boolean;
  fallback?: string;
}

export function formatTimestampLocal(ts: string, options: TimestampFormatOptions = {}) {
  const { fallback = "-", includeDate = true, includeOffset = false, includeSeconds = true } = options;
  const parts = datePartsLocal(ts);
  if (!parts) {
    return ts.trim() || fallback;
  }

  const dateText = `${parts.year}-${pad2(parts.month)}-${pad2(parts.day)}`;
  const timeText = includeSeconds ? `${pad2(parts.hours)}:${pad2(parts.minutes)}:${pad2(parts.seconds)}` : `${pad2(parts.hours)}:${pad2(parts.minutes)}`;
  const offsetText = includeOffset ? ` ${formatLocalTimeZoneLabel(parts.date)}` : "";
  return `${includeDate ? `${dateText} ` : ""}${timeText}${offsetText}`.trim();
}

export function currentLocalMinutes() {
  const now = new Date();
  return now.getHours() * 60 + now.getMinutes();
}

export function formatLocalDateCompact(date = new Date()) {
  return `${date.getFullYear()}${pad2(date.getMonth() + 1)}${pad2(date.getDate())}`;
}
