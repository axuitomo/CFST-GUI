import { afterEach, describe, expect, it } from "vitest";
import { applyLanguagePreference, setSystemLocaleForTest } from "../i18n";
import { detectSourceNameFromUrl, isDefaultSourceName } from "./names";

// 链接与期望名称对应 https://bestcf.pages.dev/ 的「优选域名 BestDomain (#yxym)」「优选IP BestIP (#yxip)」「优选网站 (#yxwz)」清单。
const CASES: [string, string][] = [
  // #yxym 优选域名 BestDomain
  ["https://bestcf.pages.dev/domain/all.txt", "精选域名 全量"],
  ["https://bestcf.pages.dev/domain/mini.txt", "精选域名 迷你"],
  ["https://bestcf.pages.dev/domain/Domain-Asia.txt", "精选域名 亚洲"],
  ["https://bestcf.pages.dev/vps789/top10.txt", "VPS789 TOP10"],
  ["https://bestcf.pages.dev/vps789/top20.txt", "VPS789 TOP20"],
  ["https://bestcf.pages.dev/vps789/top50.txt", "VPS789 TOP50"],
  ["https://bestcf.pages.dev/vps789/top100.txt", "VPS789 TOP100"],
  ["https://bestcf.pages.dev/vps789/top20-8443.txt", "VPS789 TOP20 8443"],
  ["https://bestcf.pages.dev/domain/ygkkk/all.txt", "YGKKK"],
  ["https://bestcf.pages.dev/domain/qms/all.txt", "QMS"],
  ["https://bestcf.pages.dev/domain/ircf/all.txt", "IRCF 域名"],
  ["https://bestcf.eu.cc/domain/all.txt", "精选域名 全量"],

  // #yxip 优选IP BestIP
  ["https://bestcf.pages.dev/wetest/ipv4.txt", "WeTest"],
  ["https://bestcf.pages.dev/uouin/all.txt", "UOUIN"],
  ["https://bestcf.pages.dev/xinyitang3/ipv4.txt", "Mia"],
  ["https://bestcf.pages.dev/lzj/all.txt", "LZJ"],
  ["https://bestcf.pages.dev/cfyes/ipv4.txt", "CFYes IPv4"],
  ["https://bestcf.pages.dev/cfyes/ipv6.txt", "CFYes IPv6"],
  ["https://addressesapi.090227.xyz/CloudFlareYes", "CM API"],
  ["https://api.soso.sryze.cc/AutoSubFBot.txt", "天诚 5"],
  ["https://bestcf.pages.dev/tiancheng/all.txt", "天诚 1 全量"],
  ["https://bestcf.pages.dev/tiancheng/mini.txt", "天诚 1 迷你"],
  ["https://bestcf.pages.dev/tiancheng/hk.txt", "天诚 1 HK"],
  ["https://bestcf.pages.dev/tiancheng2/all.txt", "天诚 2 全量"],
  ["https://bestcf.pages.dev/tiancheng2/de.txt", "天诚 2 DE"],
  ["https://bestcf.pages.dev/gslege/Cfxyz.txt", "Gslege 测速"],
  ["https://bestcf.pages.dev/gslege/SG.txt", "Gslege SG"],
  ["https://cf.junzhen.qzz.io/best_ips.txt", "MJZ 联通"],
  ["https://cf.junzhen.qzz.io/best_ips_bj.txt", "MJZ 电信"],
  ["https://raw.githubusercontent.com/svip-s/cloudflare_ip/refs/heads/main/best_ips.txt", "SS 移动"],
  ["https://raw.githubusercontent.com/love-ztm/cfip/refs/heads/main/best_ips.txt", "LZ 电信"],
  ["https://raw.githubusercontent.com/love-ztm/cfip/refs/heads/main/ubest_ips.txt", "LZ 联通"],
  ["https://bestcf.pages.dev/zhixuanwang/ipv4-onlyip.txt", "ZhiXuan"],
  ["https://addressesapi.090227.xyz/ip.164746.xyz", "ZhiXuan 备用"],
  ["https://bestcf.pages.dev/vvhan/ipv4.txt", "vvHan IPv4"],
  ["https://bestcf.pages.dev/vvhan/ipv6.txt", "vvHan IPv6"],
  ["https://raw.githubusercontent.com/ymyuuu/IPDB/refs/heads/main/BestCF/bestcfv4.txt", "MingYu IPv4"],
  ["https://raw.githubusercontent.com/ymyuuu/IPDB/refs/heads/main/BestCF/bestcfv6.txt", "MingYu IPv6"],
  ["https://raw.githubusercontent.com/yuanxiawan/cfipv4db/refs/heads/main/cfip.txt", "Yuanxiawan"],
  ["https://bestcf.pages.dev/cmliu/all.txt", "CM 1"],
  ["https://raw.githubusercontent.com/cmliu/WorkerVless2sub/refs/heads/main/addressesapi.txt", "CM 3"],
  ["https://raw.githubusercontent.com/LancelotRar/best-cf-ips/refs/heads/main/best-cf-ip-scanned-top100.txt", "LancelotRar TOP100"],
  ["https://raw.githubusercontent.com/joname1/BestCFip/refs/heads/main/ipv4.txt", "Joname IPv4"],
  ["https://raw.githubusercontent.com/joname1/BestCFip/refs/heads/main/ipv6.txt", "Joname IPv6"],
  ["https://raw.githubusercontent.com/ahang39/router/refs/heads/main/all.txt", "Ahang"],
  ["https://raw.githubusercontent.com/einsitang/my-fast-cf-ip/refs/heads/master/fastips.txt", "Einsitang"],
  ["https://raw.githubusercontent.com/hubbylei/bestcf/refs/heads/main/bestcf.txt", "Hubbylei"],
  ["https://raw.githubusercontent.com/gshtwy/CF-DNS-Clone/refs/heads/main/wetest-cloudflare-v4.txt", "天诚 4"],
  ["https://raw.githubusercontent.com/JieChaoCC/cf-ip-auto/refs/heads/main/data/ipapi.txt", "JieChaoCC"],
  ["https://bestcf.pages.dev/ircf/ipv4.txt", "IRCF"],
  ["https://bestcf.pages.dev/nirevil/ipv4.txt", "NiREvil IPv4"],
  ["https://bestcf.pages.dev/nirevil/ipv6.txt", "NiREvil IPv6"],
  ["https://bestcf.pages.dev/random-region/US/50.txt", "按地区随机 US"],
  ["https://090227.pages.dev/bestcf?isp=all&ips=20", "CM 三网"],
  ["https://090227.pages.dev/bestcf?isp=ct&ips=50", "CM 电信"],
  ["https://090227.pages.dev/bestcf?isp=cu&ips=50", "CM 联通"],
  ["https://090227.pages.dev/bestcf?isp=cmcc&ips=50", "CM 移动"],
  ["https://bestcf.pages.dev/WARP/WARP-MINI.txt", "WARP 迷你"],
  ["https://bestcf.pages.dev/WARP/WARP-IPv6.txt", "WARP IPv6"],
  ["https://bestcf.pages.dev/WARP/WARP-MINI-443.txt", "WARP 迷你 443"],
  ["https://bestcf.pages.dev/WARP/WARP-MINI-8443.txt", "WARP 迷你 8443"],
  ["https://warp-masque-bestip.pages.dev/?ips=50&level=all&port=random", "WARP 通用段"],
  ["https://warp-masque-bestip.pages.dev/?ips=50&level=p0&port=random", "WARP 核心段"],
  ["https://warp-masque-bestip.pages.dev/?ips=50&level=198&port=random", "WARP One"],
  ["https://warp-masque-bestip.pages.dev/?ips=50&level=197&port=random", "WARP GW MASQUE"],
  ["https://warp-masque-bestip.pages.dev/?ips=50&level=193&port=random", "WARP GW WG"],
  ["https://warp-masque-bestip.pages.dev/?ips=50&level=192&port=random", "WARP 旧版主段"],
  ["https://warp-masque-bestip.pages.dev/?ips=50&level=p0&port=443", "WARP 核心段 443"],
  ["sub://sub.cmliussss.net#CM", "CM"],
  ["sub://google.sosorg.nyc.mn#天诚1", "天诚 1"],
  ["https://bestcf.pages.dev/entryip/50.txt", "Endpoint IP"],
  ["https://bestcf.pages.dev/luoli/all.txt", "LuoLi"],
  ["https://bestcf.pages.dev/kristi/all.txt", "Kristi"],
  ["https://bestcf.pages.dev/moistr/all.txt", "MoistR"],
  ["https://bestcf.pages.dev/yutian/all.txt", "YuTian"],
  ["https://raw.githubusercontent.com/Fiatnorm/OptiDomain-Pages/refs/heads/main/optimized_cf_ips.txt", "Fiatnorm"],
  ["https://bestcf.pages.dev/tiancheng3/all.txt", "天诚 3 全量"],
  ["https://bestcf.pages.dev/tiancheng3/mini.txt", "天诚 3 迷你"],

  // #yxwz 优选网站
  ["https://vps789.com/cfip/?remarks=domain", "VPS789"],
  ["https://cf.090227.xyz/", "CM"],
  ["https://api.uouin.com/cloudflare.html", "麒麟"],
  ["https://www.wetest.vip/page/cloudfront/address_v4.html", "微测"],
  ["https://ipdb.api.030101.xyz/", "IPDB"],
  ["https://ipdb.api.030101.xyz/?type=cfv4", "IPDB IPv4"],
  ["https://stock.hostmonit.com/CloudFlareYes", "HostMonit"],
  ["https://cf.vvhan.com/", "vvHan"],
  ["https://www.byoip.top/", "NB"],

  // 其它内建与镜像
  ["https://cdn.jsdelivr.net/gh/XIU2/CloudflareSpeedTest@master/ip.txt", "CloudflareSpeedTest IPv4"],
  ["https://cdn.jsdelivr.net/gh/XIU2/CloudflareSpeedTest@master/ipv6.txt", "CloudflareSpeedTest IPv6"],
  ["https://raw.githubusercontent.com/Senflare/Senflare-IP/refs/heads/main/IPlist-Pro.txt", "Senflare"],
  ["https://github.com/HandsomeMJZ/cfip-tools", "HandsomeMJZ"],
];

describe("source name detection", () => {
  afterEach(() => {
    setSystemLocaleForTest(null);
    applyLanguagePreference("auto");
  });

  it("names all cards listed across bestcf.pages.dev #yxym, #yxip and #yxwz", () => {
    for (const [url, name] of CASES) {
      expect(detectSourceNameFromUrl(url), url).toBe(name);
    }
  });

  it("uses localized English preset names when locale is en-US", () => {
    setSystemLocaleForTest("en-US");
    applyLanguagePreference("en-US");
    expect(detectSourceNameFromUrl("https://bestcf.pages.dev/domain/all.txt")).toBe("BestDomain All");
    expect(detectSourceNameFromUrl("https://bestcf.pages.dev/domain/mini.txt")).toBe("BestDomain Mini");
    expect(detectSourceNameFromUrl("https://bestcf.pages.dev/domain/Domain-Asia.txt")).toBe("BestDomain Asia");
    expect(detectSourceNameFromUrl("https://bestcf.pages.dev/domain/ircf/all.txt")).toBe("IRCF Domain");
    expect(detectSourceNameFromUrl("https://bestcf.pages.dev/tiancheng/all.txt")).toBe("Tiancheng 1 All");
    expect(detectSourceNameFromUrl("https://bestcf.pages.dev/random-region/US/50.txt")).toBe("Random US");
    expect(detectSourceNameFromUrl("https://090227.pages.dev/bestcf?isp=ct&ips=50")).toBe("CM Telecom");
    expect(detectSourceNameFromUrl("https://bestcf.pages.dev/WARP/WARP-MINI-443.txt")).toBe("WARP Mini 443");
    expect(detectSourceNameFromUrl("https://warp-masque-bestip.pages.dev/?ips=50&level=p0&port=443")).toBe("WARP Core 443");
    expect(detectSourceNameFromUrl("https://www.wetest.vip/page/cloudfront/address_v4.html")).toBe("WeTest");
    expect(detectSourceNameFromUrl("https://api.uouin.com/cloudflare.html")).toBe("Qilin");
    expect(detectSourceNameFromUrl("https://cf.junzhen.qzz.io/best_ips_bj.txt")).toBe("MJZ Telecom");
    expect(detectSourceNameFromUrl("sub://google.sosorg.nyc.mn#天诚1")).toBe("Tiancheng 1");
  });

  it("falls back to the provider segment instead of format or count tokens", () => {
    expect(detectSourceNameFromUrl("https://bestcf.pages.dev/hanfeng/ipv4.txt")).toBe("Hanfeng");
    expect(detectSourceNameFromUrl("https://unknown.example.com/best-cf-ips/all.txt")).toBe("Best Cf Ips");
    expect(detectSourceNameFromUrl("https://cdn.jsdelivr.net/gh/someone/custom-list@main/50.txt")).toBe("Custom List");
  });

  it("does not misclassify unrelated URLs containing short substrings like jz", () => {
    expect(detectSourceNameFromUrl("https://example.com/jzz-mirror/ips.txt")).toBe("Jzz Mirror");
    expect(detectSourceNameFromUrl("https://evil-uouin.com/cloudflare.html")).not.toBe("麒麟");
    expect(detectSourceNameFromUrl("https://evil-wetest.vip/page/cloudfront/address_v4.html")).not.toBe("微测");
  });

  it("recognizes default and imported placeholder names", () => {
    expect(detectSourceNameFromUrl("")).toBe("");
    expect(isDefaultSourceName("")).toBe(true);
    expect(isDefaultSourceName("输入源 1")).toBe(true);
    expect(isDefaultSourceName("导入源 2")).toBe(true);
    expect(isDefaultSourceName("WeTest")).toBe(false);
  });
});
