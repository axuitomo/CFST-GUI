import { describe, expect, it } from "vitest";
import { createDefaultSettingsForm, deriveTraceURL, reorderFileTestURLs } from "./settingsForm";

describe("deriveTraceURL", () => {
  it("把文件测速URL换成 /cdn-cgi/trace", () => {
    expect(deriveTraceURL("https://speed.cloudflare.com/__down?bytes=99999999")).toBe("https://speed.cloudflare.com/cdn-cgi/trace");
    expect(deriveTraceURL(" https://probe.example.net/base/path#frag ")).toBe("https://probe.example.net/cdn-cgi/trace");
  });

  it("无法解析时返回空串", () => {
    expect(deriveTraceURL("")).toBe("");
    expect(deriveTraceURL("not a url")).toBe("");
  });
});

describe("reorderFileTestURLs", () => {
  it("支持上下移动并保持边界安全", () => {
    const list = ["https://a.test/1", "https://b.test/2", "https://c.test/3"];
    expect(reorderFileTestURLs(list, 0, 2)).toEqual(["https://b.test/2", "https://c.test/3", "https://a.test/1"]);
    expect(reorderFileTestURLs(list, 2, 0)).toEqual(["https://c.test/3", "https://a.test/1", "https://b.test/2"]);
    expect(reorderFileTestURLs(list, 1, 1)).toEqual(list);
    expect(reorderFileTestURLs(list, -1, 1)).toEqual(list);
    expect(reorderFileTestURLs(list, 0, 9)).toEqual(list);
  });
});

describe("createDefaultSettingsForm", () => {
  it("每次调用返回独立的全新对象", () => {
    const a = createDefaultSettingsForm();
    const b = createDefaultSettingsForm();
    expect(a).not.toBe(b);
    expect(a).toEqual(b);
    a.dnsProviders.push({} as never);
    expect(b.dnsProviders).toHaveLength(0);
  });

  it("锁定设置默认值契约（字段集与取值）", () => {
    expect(createDefaultSettingsForm()).toMatchInlineSnapshot(`
      {
        "autoCheckUpdates": true,
        "canaryCooldownMinutes": 30,
        "canaryDisableLevel3DuringPeakHours": false,
        "canaryLevel1FailThreshold": 3,
        "canaryLevel1IntervalMinutes": 0,
        "canaryLevel1IntervalMinutesDraft": 5,
        "canaryLevel1TriggerMode": "disabled",
        "canaryLevel2DailyTimes": "",
        "canaryLevel2IntervalMinutes": 0,
        "canaryLevel2IntervalMinutesDraft": 60,
        "canaryLevel2MinDownloadMBs": 0,
        "canaryLevel2TriggerMode": "disabled",
        "canaryMinKeepIPs": 1,
        "canaryProviderIds": [],
        "comment": "",
        "dnsProviders": [],
        "emailEnabled": false,
        "emailFrom": "",
        "emailHost": "",
        "emailPassword": "",
        "emailPort": 587,
        "emailTo": "",
        "emailUseTLS": true,
        "emailUsername": "",
        "exportCSVEncoding": "utf-8",
        "exportFileName": "",
        "exportFileNameTemplate": "",
        "exportOverwrite": "replace_on_start",
        "exportPortPolicy": "separate_column",
        "exportTargetDir": "",
        "exportTargetUri": "",
        "githubAPIBaseURL": "",
        "githubBranch": "main",
        "githubCSVHeaderTemplate": "",
        "githubCSVRowTemplate": "",
        "githubCommitMessageTemplate": "CFST results {date} {time}",
        "githubExportEnabled": false,
        "githubFormat": "csv",
        "githubLastExportAt": "",
        "githubOwner": "axuitomo",
        "githubPathTemplate": "cfst-results/{date}/{time}-{task_id}.csv",
        "githubRepo": "CFST-GUI",
        "githubTXTRowTemplate": "{ip}",
        "githubToken": "",
        "hideDnsView": false,
        "language": "auto",
        "maintenanceBackupMaxFiles": 5,
        "maintenanceBackupMaxTotalMB": 16,
        "maintenanceBackupRetentionDays": 30,
        "maintenanceCompletedTaskRetentionDays": 7,
        "maxLossRate": 0.15,
        "maxTcpLatencyMs": null,
        "minDelayMs": 0,
        "minDownloadMBs": 0,
        "postProbePushCloudflareEnabled": true,
        "postProbePushGitHubEnabled": false,
        "probeConcurrencyStage1": 200,
        "probeConcurrencyStage2": 6,
        "probeConcurrencyStage3": 1,
        "probeCooldownFailures": 3,
        "probeCooldownMs": 250,
        "probeDebug": false,
        "probeDebugCaptureAddress": "",
        "probeDebugCaptureEnabled": false,
        "probeDebugLogFormat": "",
        "probeDebugLogMode": "structured",
        "probeDebugLogVerbosity": "detailed",
        "probeDisableDownload": false,
        "probeDoHURL": "https://dns.alidns.com/dns-query",
        "probeDownloadBufferKB": 256,
        "probeDownloadGetConcurrency": 1,
        "probeDownloadHTTPProtocol": "auto",
        "probeDownloadHostHeader": "",
        "probeDownloadSNI": "",
        "probeDownloadSpeedMetric": "average",
        "probeDownloadSpeedSampleIntervalMs": 1000,
        "probeDownloadSuccessLimit": 0,
        "probeDownloadTimeSeconds": 4,
        "probeDownloadURLRotationOn429": true,
        "probeDownloadURLs": [
          "https://speed.cloudflare.com/__down?bytes=99999999",
          "https://st.net24.de5.net/512m",
          "https://st.net64.loc.cc/512m",
        ],
        "probeDownloadWarmupSeconds": 1,
        "probeECH": true,
        "probeECHConfig": "",
        "probeECHDomain": "cloudflare-ech.com",
        "probeEventThrottleMs": 100,
        "probeHostHeader": "",
        "probeMCISBudget": 0,
        "probeMCISConcurrency": 0,
        "probePingTimes": 4,
        "probePortPolicy": "fixed_global",
        "probePrintNum": 0,
        "probeRequestHeaders": "",
        "probeRetryBackoffMs": 0,
        "probeRetryMaxAttempts": 0,
        "probeSNI": "",
        "probeSourceColoFilterPhase": "precheck",
        "probeSourcePoolLimit": 65536,
        "probeStageLimitStage2": 0,
        "probeStageLimitStage3": 10,
        "probeStrategy": "full",
        "probeTcpJitterThresholdMs": 20,
        "probeTcpPort": 443,
        "probeTimeoutStage1Ms": 1000,
        "probeTimeoutStage2Ms": 1200,
        "probeTraceCfColo": "",
        "probeTraceCfColoMode": "allow",
        "probeTraceColoMode": "standard",
        "probeTraceURL": "",
        "probeURL": "https://speed.cloudflare.com/__down?bytes=99999999",
        "probeUserAgent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:152.0) Gecko/20100101 Firefox/152.0",
        "probeVerifyTLSCertificate": false,
        "proxied": false,
        "schedulerAutoDnsPush": true,
        "schedulerAutoGithubExport": false,
        "schedulerDailyTimes": "",
        "schedulerEnabled": false,
        "schedulerIntervalMinutes": 0,
        "schedulerIntervalMinutesDraft": 60,
        "schedulerSkipIfActive": true,
        "schedulerTriggerMode": "disabled",
        "skippedUpdateVersion": "",
        "sourceAutoDetectName": true,
        "telegramAPIBaseURL": "",
        "telegramBotToken": "",
        "telegramChatId": "",
        "telegramIncludeTopN": false,
        "telegramNotificationEnabled": false,
        "telegramPersonalChatId": "",
        "telegramTopN": 5,
        "telegramTopNRecipientMode": "chat",
        "telegramUploadRecipientMode": "chat",
        "themeDarkStart": "19:00",
        "themeLightStart": "07:00",
        "themeMode": "auto_time",
        "uploadGitHubTopN": 20,
        "webdavEnabled": false,
        "webdavLastBackupAt": "",
        "webdavLastRestoreAt": "",
        "webdavPassword": "",
        "webdavRemotePath": "cfst-gui-config.zip",
        "webdavServerURL": "",
        "webdavTimeoutSeconds": 30,
        "webdavUsername": "",
        "webhookDingTalkSecret": "",
        "webhookDingTalkURL": "",
        "webhookEnabled": false,
        "webhookHeadersJSON": "{}",
        "webhookURLs": "",
        "webhookWeComAgentID": "",
        "webhookWeComCorpID": "",
        "webhookWeComMobiles": "",
        "webhookWeComSecret": "",
        "webhookWeComURLs": "",
      }
    `);
  });
});
