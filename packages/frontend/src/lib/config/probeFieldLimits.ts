// 测速控制台抽屉与后台探测策略共用的参数边界、预设与解析工具，避免两边限幅/取整行为漂移。
export const PROBE_CONCURRENCY_STAGE1_PRESETS = [128, 200, 384] as const;
export const PROBE_SPEED_PRESETS = [5, 15, 50] as const;

export const PROBE_SOURCE_POOL_LIMIT_MIN = 1;
export const PROBE_SOURCE_POOL_LIMIT_MAX = 1_000_000;
export const PROBE_TCP_PORT_MIN = 1;
export const PROBE_TCP_PORT_MAX = 65_535;
export const PROBE_STAGE1_THREADS_MIN = 1;
export const PROBE_STAGE1_THREADS_MAX = 1_000;
export const PROBE_STAGE2_THREADS_MIN = 1;
export const PROBE_STAGE2_THREADS_MAX = 100;
export const PROBE_STAGE3_CONCURRENCY_MIN = 1;
export const PROBE_STAGE3_CONCURRENCY_MAX = 16;

/** 空串或非有限数返回 null（避免退格清空重输时写入非法值）；其余整数截断到 [min, max]。 */
export function parseClampedInt(raw: string, min: number, max: number): number | null {
  const trimmed = raw.trim();
  if (!trimmed) return null;
  const num = Number(trimmed);
  if (!Number.isFinite(num)) return null;
  return Math.min(max, Math.max(min, Math.round(num)));
}

/** 非负整数输入（如 0 = 不限制）：空串或非法值返回 null。 */
export function parseNonNegativeInt(raw: string): number | null {
  const trimmed = raw.trim();
  if (!trimmed) return null;
  const num = Number(trimmed);
  if (!Number.isFinite(num)) return null;
  return Math.max(0, Math.round(num));
}

/** 非负速度（MB/s）：保留用户输入的完整小数位，空串或负值归一化为 0。 */
export function parseNonNegativeSpeed(raw: string): number {
  const trimmed = raw.trim();
  if (!trimmed) return 0;
  const num = Number(trimmed);
  if (!Number.isFinite(num) || num <= 0) return 0;
  return num;
}

/** 第二速度阈值（MB/s）：保持 0 <= fallback <= primary。 */
export function parseClampedFallbackSpeed(raw: string, primaryMbs: number): number {
  const primary = Number.isFinite(primaryMbs) && primaryMbs > 0 ? primaryMbs : 0;
  return Math.min(primary, parseNonNegativeSpeed(raw));
}

/** 丢包率（配置里 0..1 小数）与界面整数百分比之间的统一转换。 */
export function maxLossRateToPercent(rate: number): number {
  if (!Number.isFinite(rate)) return 0;
  return Math.min(100, Math.max(0, Math.round(rate * 100)));
}

export function parseLossPercentToRate(raw: string): number | null {
  const percent = parseClampedInt(raw, 0, 100);
  return percent === null ? null : percent / 100;
}
