// 纯前端 inline 输入源实时解析估算：无网络请求，边输入边反馈 IP / CIDR / 域名 / 非法行与池上限占比。
export interface InlineInvalidLine {
  line: number;
  text: string;
}

export interface InlineSourceInspection {
  cidrCount: number;
  commentCount: number;
  domainCount: number;
  estimatedHosts: number;
  invalidLines: InlineInvalidLine[];
  ipCount: number;
  overLimit: boolean;
  poolLimit: number;
  validLines: number;
}

const IPV4_PATTERN = /^(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}$/;
const DOMAIN_PATTERN = /^(?=.{1,253}$)(?:[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z]{2,63}$/;

function isValidIPv6(value: string): boolean {
  if (!value.includes(":")) return false;
  if (!/^[0-9a-fA-F:]+$/.test(value)) return false;
  const doubleColons = value.match(/::/g);
  if (doubleColons && doubleColons.length > 1) return false;
  const groups = value.split(":").filter((part) => part.length > 0);
  if (groups.some((part) => part.length > 4)) return false;
  if (value.includes("::")) return groups.length < 8;
  return groups.length === 8;
}

function stripHostAndPort(token: string): string {
  if (token.startsWith("[")) {
    const end = token.indexOf("]");
    if (end > 1) {
      return token.slice(1, end);
    }
    return "";
  }
  const firstColon = token.indexOf(":");
  if (firstColon !== -1 && token.indexOf(":", firstColon + 1) === -1) {
    const port = token.slice(firstColon + 1);
    if (/^\d{1,5}$/.test(port)) {
      const portNum = Number(port);
      if (portNum >= 1 && portNum <= 65535) {
        return token.slice(0, firstColon);
      }
    }
    return "";
  }
  return token;
}

function estimateCidrHosts(cidr: string): number | null {
  const slash = cidr.indexOf("/");
  if (slash === -1) return null;
  const ipPart = cidr.slice(0, slash);
  const prefixRaw = cidr.slice(slash + 1);
  if (!/^\d{1,3}$/.test(prefixRaw)) return null;
  const prefix = Number(prefixRaw);
  if (IPV4_PATTERN.test(ipPart)) {
    if (prefix < 0 || prefix > 32) return null;
    const hostBits = 32 - prefix;
    return hostBits >= 24 ? 16_777_216 : 2 ** hostBits;
  }
  if (isValidIPv6(ipPart)) {
    if (prefix < 0 || prefix > 128) return null;
    const hostBits = 128 - prefix;
    return hostBits >= 24 ? 16_777_216 : 2 ** hostBits;
  }
  return null;
}

export function inspectInlineSource(content: string, poolLimit = 65536): InlineSourceInspection {
  const normalizedLimit = Number.isFinite(poolLimit) && poolLimit > 0 ? Math.trunc(poolLimit) : 65536;
  const lines = content.split(/\r?\n/);
  let ipCount = 0;
  let cidrCount = 0;
  let domainCount = 0;
  let commentCount = 0;
  let estimatedHosts = 0;
  const invalidLines: InlineInvalidLine[] = [];

  for (let i = 0; i < lines.length; i += 1) {
    const rawLine = lines[i];
    const commentIndex = rawLine.indexOf("#");
    const withoutComment = (commentIndex === -1 ? rawLine : rawLine.slice(0, commentIndex)).trim();
    if (!withoutComment) {
      if (commentIndex !== -1) commentCount += 1;
      continue;
    }
    const token = withoutComment.split(/\s+/)[0] || "";
    if (!token) continue;

    if (token.includes("/")) {
      const hosts = estimateCidrHosts(token);
      if (hosts !== null) {
        cidrCount += 1;
        estimatedHosts = Math.min(99_999_999, estimatedHosts + hosts);
        continue;
      }
      invalidLines.push({ line: i + 1, text: token });
      continue;
    }

    const host = stripHostAndPort(token);
    if (!host) {
      invalidLines.push({ line: i + 1, text: token });
      continue;
    }
    if (IPV4_PATTERN.test(host) || isValidIPv6(host)) {
      ipCount += 1;
      estimatedHosts = Math.min(99_999_999, estimatedHosts + 1);
      continue;
    }
    if (DOMAIN_PATTERN.test(host)) {
      domainCount += 1;
      estimatedHosts = Math.min(99_999_999, estimatedHosts + 1);
      continue;
    }
    invalidLines.push({ line: i + 1, text: token });
  }

  return {
    cidrCount,
    commentCount,
    domainCount,
    estimatedHosts,
    invalidLines,
    ipCount,
    overLimit: estimatedHosts > normalizedLimit,
    poolLimit: normalizedLimit,
    validLines: ipCount + cidrCount + domainCount,
  };
}
