// IPv4 / IPv6 字面量纯校验工具：供 inline 输入源估算与 DNS 推送 Diff 演练共用。
export const IPV4_PATTERN = /^(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}$/;

export function isValidIPv6(value: string): boolean {
  if (!value || !value.includes(":")) return false;
  if ((value.startsWith(":") && !value.startsWith("::")) || (value.endsWith(":") && !value.endsWith("::"))) {
    return false;
  }
  const doubleColonSplit = value.split("::");
  if (doubleColonSplit.length > 2) return false;
  const left = doubleColonSplit[0] ? doubleColonSplit[0].split(":") : [];
  const right = doubleColonSplit.length === 2 && doubleColonSplit[1] ? doubleColonSplit[1].split(":") : [];
  const targetSide = doubleColonSplit.length === 2 ? right : left;
  let ipv4Groups = 0;
  if (targetSide.length > 0 && targetSide[targetSide.length - 1].includes(".")) {
    const tail = targetSide.pop();
    if (!tail || !IPV4_PATTERN.test(tail)) return false;
    ipv4Groups = 2;
  }
  const isHexGroup = (part: string) => /^[0-9a-fA-F]{1,4}$/.test(part);
  if (!left.every(isHexGroup) || !right.every(isHexGroup)) return false;
  const totalGroups = left.length + right.length + ipv4Groups;
  return doubleColonSplit.length === 2 ? totalGroups < 8 : totalGroups === 8;
}
