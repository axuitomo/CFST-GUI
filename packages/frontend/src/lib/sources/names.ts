// 名称规则参考 https://bestcf.pages.dev/ 的「优选域名 BestDomain (#yxym)」「优选IP BestIP (#yxip)」「优选网站 (#yxwz)」清单。
// 优先按主站路径、查询参数与细分变体精确匹配，再回退到通用来源特征，避免短 token 抢占具体条目。
import { isEnglish, L } from "../i18n";

interface ParsedSourceUrl {
  raw: string;
  protocol: string;
  hostname: string;
  pathname: string;
  pathParts: string[];
  searchParams: URLSearchParams;
  hash: string;
  haystack: string;
  segments: string[];
}

interface SourceNameRule {
  name: string | (() => string);
  tokens?: string[];
  segments?: string[];
  allowAllMini?: boolean;
  allowRegion?: boolean;
  allowIpVersion?: boolean;
  ipv6Only?: boolean;
  allowTop?: boolean;
}

const REGION_CODES = new Set(["hk", "sg", "jp", "kr", "us", "tw", "de", "uk", "gb", "ca", "fr", "nl", "au"]);

function ispLabel(isp: string): string {
  const labels: Record<string, [string, string]> = {
    all: ["三网", "All ISP"],
    ct: ["电信", "Telecom"],
    cu: ["联通", "Unicom"],
    cmcc: ["移动", "Mobile"],
  };
  const pair = labels[isp];
  return pair ? L(pair[0], pair[1]) : "";
}

function warpLevelLabel(level: string): string {
  const labels: Record<string, [string, string]> = {
    all: ["通用段", "General"],
    p0: ["核心段", "Core"],
    p1: ["P1", "P1"],
    p2: ["P2", "P2"],
    p3: ["P3", "P3"],
    "198": ["One", "One"],
    "197": ["GW MASQUE", "GW MASQUE"],
    "193": ["GW WG", "GW WG"],
    "192": ["旧版主段", "Legacy"],
  };
  const pair = labels[level];
  return pair ? L(pair[0], pair[1]) : "";
}

function subHostName(hostname: string): string {
  const labels: Record<string, [string, string]> = {
    "sub.cmliussss.net": ["CM 订阅", "CM Sub"],
    "sub.mia.xx.kg": ["Mia 订阅", "Mia Sub"],
    "google.sosorg.nyc.mn": ["天诚 1 订阅", "Tiancheng 1 Sub"],
    "baidu.sosorg.nyc.mn": ["天诚 2 订阅", "Tiancheng 2 Sub"],
    "owo.o00o.ooo": ["MoistR 订阅", "MoistR Sub"],
    "loli.sub.us.ci": ["洛璃 订阅", "LuoLi Sub"],
    "sub.us.ci": ["洛璃 订阅", "LuoLi Sub"],
    "sub.lzjbaby.com": ["LZJ 订阅", "LZJ Sub"],
    "sub.xdu.qzz.io": ["辣椒炒肉少放辣 订阅", "Lajiao Sub"],
    "sub.995677.xyz": ["S5公益 订阅", "S5 Public Sub"],
    "sub.ais.sld.tw": ["青云志 订阅", "Qingyunzhi Sub"],
    "sub.eooce.xx.kg": ["老王 订阅", "LaoWang Sub"],
    "sub.keaeye.icu": ["文烨 订阅", "Wenye Sub"],
    "sub.mot.cloudns.biz": ["Kristi 订阅", "Kristi Sub"],
    "zrf.zrf.me": ["周润发 订阅", "ZRF Sub"],
    "sub.danfeng.eu.org": ["DanFeng 订阅", "DanFeng Sub"],
  };
  const pair = labels[hostname];
  return pair ? L(pair[0], pair[1]) : "";
}

const SOURCE_NAME_RULES: SourceNameRule[] = [
  { name: () => L("ZhiXuan 备用", "ZhiXuan Backup"), tokens: ["164746"] },
  { name: "ZhiXuan", tokens: ["zhixuanwang", "zhixuan"] },
  { name: "CM API", tokens: ["addressesapi.090227"] },
  { name: "CM 3", tokens: ["workervless2sub"] },
  { name: "CM 1", tokens: ["/cmliu/"] },
  { name: () => L("天诚 5", "Tiancheng 5"), tokens: ["soso.sryze"] },
  { name: () => L("天诚 4", "Tiancheng 4"), tokens: ["gshtwy"] },
  { name: "WeTest", tokens: ["wetest"], ipv6Only: true },
  { name: "UOUIN", tokens: ["uouin"] },
  { name: "Mia", tokens: ["xinyitang"] },
  { name: "LZJ", tokens: ["/lzj/"] },
  { name: "CFYes", tokens: ["cfyes"], allowIpVersion: true },
  { name: "HostMonit", tokens: ["hostmonit"] },
  { name: () => L("天诚 3", "Tiancheng 3"), tokens: ["tiancheng3"], allowAllMini: true },
  { name: () => L("天诚 2", "Tiancheng 2"), tokens: ["tiancheng2"], allowAllMini: true, allowRegion: true },
  { name: () => L("天诚 1", "Tiancheng 1"), tokens: ["tiancheng"], allowAllMini: true, allowRegion: true },
  { name: "vvHan", tokens: ["vvhan"], allowIpVersion: true },
  { name: "MingYu", tokens: ["ymyuuu", "mingyu"], allowIpVersion: true },
  { name: "Yuanxiawan", tokens: ["yuanxiawan"] },
  { name: "LancelotRar", tokens: ["lancelotrar"], allowTop: true },
  { name: "Joname", tokens: ["joname"], allowIpVersion: true },
  { name: "Ahang", tokens: ["ahang"] },
  { name: "Einsitang", tokens: ["einsitang"] },
  { name: "Hubbylei", tokens: ["hubbylei"] },
  { name: "Senflare", tokens: ["senflare"] },
  { name: "JieChaoCC", tokens: ["jiechaocc"] },
  { name: "IRCF", tokens: ["ircf"], ipv6Only: true },
  { name: "NiREvil", tokens: ["nirevil"], allowIpVersion: true },
  { name: "Endpoint IP", tokens: ["/entryip/"] },
  { name: "LuoLi", tokens: ["luoli"] },
  { name: "Kristi", tokens: ["kristi"] },
  { name: "MoistR", tokens: ["moistr"] },
  { name: "YuTian", tokens: ["yutian"] },
  { name: "Fiatnorm", tokens: ["fiatnorm"] },
  { name: "IPDB", tokens: ["ipdb.api", "030101"], allowIpVersion: true },
  { name: "NB", tokens: ["byoip"] },
  { name: "HandsomeMJZ", tokens: ["handsomemjz"] },
  { name: "JZ", segments: ["jz"] },
];

function parseSourceUrl(value: string): URL | null {
  const trimmed = value.trim();
  if (!trimmed) return null;
  try {
    return new URL(trimmed.startsWith("//") ? `https:${trimmed}` : trimmed);
  } catch {
    try {
      return new URL(`https://${trimmed}`);
    } catch {
      return null;
    }
  }
}

function decodeUrlPart(value: string): string {
  try {
    return decodeURIComponent(value);
  } catch {
    return value;
  }
}

function parseUrlParts(value: string): ParsedSourceUrl | null {
  const raw = value.trim();
  if (!raw) return null;
  const parsed = parseSourceUrl(raw);
  if (!parsed) {
    const lower = raw.toLowerCase();
    return {
      raw,
      protocol: "",
      hostname: "",
      pathname: lower,
      pathParts: lower.split("/").filter(Boolean),
      searchParams: new URLSearchParams(),
      hash: "",
      haystack: `${lower} ${lower.replace(/[^a-z0-9]+/g, "")}`,
      segments: lower.split(/[^a-z0-9]+/).filter(Boolean),
    };
  }
  const hostname = parsed.hostname.toLowerCase();
  const pathname = decodeUrlPart(parsed.pathname || "").toLowerCase();
  const compact = `${hostname}${pathname}`.replace(/[^a-z0-9]+/g, "");
  return {
    raw,
    protocol: parsed.protocol.toLowerCase(),
    hostname,
    pathname,
    pathParts: pathname.split("/").filter(Boolean),
    searchParams: parsed.searchParams,
    hash: decodeUrlPart((parsed.hash || "").replace(/^#/, "")).trim(),
    haystack: `${hostname}${pathname} ${compact}`.toLowerCase(),
    segments: [...hostname.split("."), ...pathname.split(/[^a-z0-9]+/)].filter(Boolean),
  };
}

const hasAnyToken = (parts: ParsedSourceUrl, tokens: string[]) => tokens.some((token) => parts.segments.includes(token) || parts.haystack.includes(token));
const lastStem = (parts: ParsedSourceUrl) => (parts.pathParts[parts.pathParts.length - 1] || "").replace(/\.[a-z0-9]{1,8}$/i, "").toLowerCase();
const joinName = (base: string, suffix?: string) => (suffix ? `${base} ${suffix}` : base);
const isBestCfHost = (hostname: string) => hostname === "bestcf.pages.dev" || hostname === "bestcf.eu.cc";
const isHostOrSubdomain = (hostname: string, domain: string) => hostname === domain || hostname.endsWith(`.${domain}`);

function queryParam(parts: ParsedSourceUrl, key: string): string {
  for (const [k, v] of parts.searchParams.entries()) {
    if (k.toLowerCase() === key.toLowerCase()) return v.trim().toLowerCase();
  }
  return "";
}

function detectIpVersionSuffix(parts: ParsedSourceUrl): string {
  const stem = lastStem(parts);
  const typeParam = queryParam(parts, "type");
  if (/(?:^|[^a-z0-9])(ipv?4|cfv4|address_v4|bestcfv4)(?:$|[^a-z0-9])/.test(stem) || typeParam === "cfv4" || typeParam === "v4") return "IPv4";
  if (/(?:^|[^a-z0-9])(ipv?6|cfv6|address_v6|bestcfv6)(?:$|[^a-z0-9])/.test(stem) || typeParam === "cfv6" || typeParam === "v6") return "IPv6";
  return "";
}

function detectRuleSuffix(parts: ParsedSourceUrl, rule: SourceNameRule): string {
  const stem = lastStem(parts);
  if (rule.allowAllMini) {
    if (stem === "all") return L("全量", "All");
    if (stem === "mini") return L("迷你", "Mini");
  }
  if (rule.allowRegion && REGION_CODES.has(stem)) return stem.toUpperCase();
  if (rule.allowTop) {
    const topMatch = stem.match(/top(\d+)/);
    if (topMatch) return `TOP${topMatch[1]}`;
  }
  if (rule.allowIpVersion) return detectIpVersionSuffix(parts);
  if (rule.ipv6Only) return detectIpVersionSuffix(parts) === "IPv6" ? "IPv6" : "";
  return "";
}

function detectSpecialSourceName(parts: ParsedSourceUrl): string {
  const { pathParts, hostname } = parts;
  const stem = lastStem(parts);

  if (parts.protocol === "sub:") {
    const cleanRemark = isEnglish.value ? parts.hash.replace(/^天诚(\d+)$/, "Tiancheng $1").trim() : parts.hash.replace(/^天诚(\d+)$/, "天诚 $1").trim();
    return cleanRemark || subHostName(hostname) || "";
  }
  if (isBestCfHost(hostname) && pathParts[0] === "domain") {
    if (pathParts[1] === "ygkkk") return "YGKKK";
    if (pathParts[1] === "qms") return "QMS";
    if (pathParts[1] === "ircf") return L("IRCF 域名", "IRCF Domain");
    if (stem === "all") return L("精选域名 全量", "BestDomain All");
    if (stem === "mini") return L("精选域名 迷你", "BestDomain Mini");
    if (stem === "domain-asia" || stem === "asia") return L("精选域名 亚洲", "BestDomain Asia");
    return L("精选域名", "BestDomain");
  }
  if (pathParts[0] === "random-region" && pathParts[1]) return L("按地区随机 {region}", "Random {region}", { region: pathParts[1].toUpperCase() });
  if (isBestCfHost(hostname) && pathParts[0] === "warp") {
    if (stem === "warp-mini-443") return L("WARP 迷你 443", "WARP Mini 443");
    if (stem === "warp-mini-8443") return L("WARP 迷你 8443", "WARP Mini 8443");
    if (stem === "warp-mini") return L("WARP 迷你", "WARP Mini");
    if (stem === "warp-ipv6" || stem.includes("ipv6")) return "WARP IPv6";
    return "WARP";
  }
  if (hostname.includes("warp-masque-bestip")) {
    const label = warpLevelLabel(queryParam(parts, "level"));
    const port = queryParam(parts, "port");
    return joinName(label ? `WARP ${label}` : "WARP", /^\d+$/.test(port) ? port : "");
  }
  if (hasAnyToken(parts, ["vps789"])) {
    const topMatch = stem.match(/^top(\d+)(?:-(\d+))?$/);
    if (topMatch) return joinName(`VPS789 TOP${topMatch[1]}`, topMatch[2]);
    return "VPS789";
  }
  if (isHostOrSubdomain(hostname, "wetest.vip")) return L("微测", "WeTest");
  if (isHostOrSubdomain(hostname, "uouin.com")) return L("麒麟", "Qilin");
  if (hasAnyToken(parts, ["gslege"])) {
    if (stem === "cfxyz") return L("Gslege 测速", "Gslege Speedtest");
    return joinName("Gslege", REGION_CODES.has(stem) ? stem.toUpperCase() : "");
  }
  if (hasAnyToken(parts, ["junzhen"])) return stem === "best_ips_bj" ? L("MJZ 电信", "MJZ Telecom") : stem === "best_ips" ? L("MJZ 联通", "MJZ Unicom") : "MJZ";
  if (hasAnyToken(parts, ["/svip-s/"])) return stem === "best_ips" ? L("SS 移动", "SS Mobile") : "SS";
  if (hasAnyToken(parts, ["love-ztm"])) return stem === "ubest_ips" ? L("LZ 联通", "LZ Unicom") : stem === "best_ips" ? L("LZ 电信", "LZ Telecom") : "LZ";
  if (hasAnyToken(parts, ["cloudflarespeedtest"])) return stem === "ip" || stem === "ipv4" ? "CloudflareSpeedTest IPv4" : stem === "ipv6" ? "CloudflareSpeedTest IPv6" : "CloudflareSpeedTest";
  return "";
}

function detectStructuredSourceName(parts: ParsedSourceUrl): string {
  const special = detectSpecialSourceName(parts);
  if (special) return special;

  for (const rule of SOURCE_NAME_RULES) {
    const matched = (rule.tokens && hasAnyToken(parts, rule.tokens)) || (rule.segments && rule.segments.some((segment) => parts.segments.includes(segment)));
    if (matched) {
      const baseName = typeof rule.name === "function" ? rule.name() : rule.name;
      return joinName(baseName, detectRuleSuffix(parts, rule));
    }
  }

  if (hasAnyToken(parts, ["090227"])) {
    return joinName("CM", ispLabel(queryParam(parts, "isp")));
  }
  return "";
}

function titleFromToken(value: string): string {
  const cleaned = value
    .replace(/@[^/]+$/, "")
    .replace(/\.[a-z0-9]{1,8}$/i, "")
    .replace(/[_-]+/g, " ")
    .trim();
  if (!cleaned) return "";
  return cleaned
    .split(/\s+/)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join(" ");
}

const GENERIC_SKIP_SEGMENT = /^(?:top\d*(?:-\d+)?|ipv?[46]|cfv[46]|all|mini|best|best[_-]?ips?|fastips?|ips?|onlyip|txt|csv|list|index|html|addressesapi|ipapi|\d+)(?:\.[a-z0-9]{1,8})?$/i;

function genericSourceName(value: string): string {
  const parsed = parseSourceUrl(value);
  if (!parsed) return titleFromToken(value);
  const pathSegments = decodeUrlPart(parsed.pathname || "")
    .split("/")
    .map((part) => part.trim())
    .filter(Boolean);
  // 跳过排序、数量与格式片段，让镜像链接取到上游来源名而不是 "Ipv4"/"50"。
  const usefulPathSegment = [...pathSegments].reverse().find((part) => !GENERIC_SKIP_SEGMENT.test(part));
  const fromPath = usefulPathSegment ? titleFromToken(usefulPathSegment) : "";
  if (fromPath) return fromPath;
  const hostParts = parsed.hostname.split(".").filter(Boolean);
  const hostRoot = hostParts.length > 2 ? hostParts[hostParts.length - 3] : hostParts[0];
  return titleFromToken(hostRoot || parsed.hostname);
}

export function detectSourceNameFromUrl(value: string): string {
  const parts = parseUrlParts(value);
  if (!parts || !parts.haystack) return "";
  return detectStructuredSourceName(parts) || genericSourceName(value);
}

export function isDefaultSourceName(value: string): boolean {
  const trimmed = value.trim();
  return trimmed === "" || /^(?:输入源|导入源|Source|Imported Source)\s*\d+$/i.test(trimmed);
}
