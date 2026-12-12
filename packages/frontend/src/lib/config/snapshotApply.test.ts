// configSnapshotApply 特征测试（重构计划 §4.2：persist 链先锁输入→输出）。
import { describe, expect, it, vi } from "vitest";
import { reactive, ref } from "vue";
import { normalizeConfigSnapshot } from "../bridge";
import { applyConfigSnapshotFrom, type ConfigSnapshotApplyDeps } from "./snapshotApply";
import { createDefaultSettingsForm, DEFAULT_BACKUP_FILE_TEST_URL, DEFAULT_FILE_TEST_URL, DEFAULT_PROBE_USER_AGENT, DEFAULT_SECONDARY_BACKUP_FILE_TEST_URL } from "./settingsForm";
import type { SourceDraft } from "../sources/types";
import type { SourceGroupIPMode } from "../sources/groups";

function makeDeps(overrides: Partial<ConfigSnapshotApplyDeps> = {}) {
  const settings = reactive(createDefaultSettingsForm());
  const sourceGroupIPMode = ref<SourceGroupIPMode>("traverse");
  const sources = ref<SourceDraft[]>([]);
  const applyDNSProvidersFromSnapshot = vi.fn();
  const captureDownloadSpeedTaskConfig = vi.fn();
  const deps: ConfigSnapshotApplyDeps = {
    settings,
    sourceGroupIPMode,
    sources,
    applyDNSProvidersFromSnapshot,
    isTaskActive: () => false,
    isDownloadSpeedTaskConfigCaptured: () => false,
    captureDownloadSpeedTaskConfig,
    ...overrides,
  };
  return { deps, settings, sourceGroupIPMode, sources, applyDNSProvidersFromSnapshot, captureDownloadSpeedTaskConfig };
}

describe("hydration defaults", () => {
  it("empty snapshot restores canonical defaults", () => {
    const { deps, settings } = makeDeps();
    applyConfigSnapshotFrom(normalizeConfigSnapshot({}), deps);
    expect(settings.probeURL).toBe(DEFAULT_FILE_TEST_URL);
    expect(settings.probeDownloadURLs).toEqual([DEFAULT_FILE_TEST_URL, DEFAULT_BACKUP_FILE_TEST_URL, DEFAULT_SECONDARY_BACKUP_FILE_TEST_URL]);
    expect(settings.probeDownloadURLRotationOn429).toBe(true);
    expect(settings.probeUserAgent).toBe(DEFAULT_PROBE_USER_AGENT);
    expect(settings.themeMode).toBe("auto_time");
    expect(settings.webdavRemotePath).toBe("cfst-gui-config.zip");
    expect(settings.githubBranch).toBe("main");
    expect(settings.exportOverwrite).toBe("replace_on_start");
    expect(settings.probeStrategy).toBe("full");
    expect(settings.probeDisableDownload).toBe(false);
  });

  it("scheduler draft follows committed interval or falls back to 60", () => {
    const { deps, settings } = makeDeps();
    applyConfigSnapshotFrom(normalizeConfigSnapshot({ scheduler: { interval_minutes: 30 } }), deps);
    expect(settings.schedulerIntervalMinutes).toBe(30);
    expect(settings.schedulerIntervalMinutesDraft).toBe(30);
    settings.schedulerIntervalMinutesDraft = -1;
    applyConfigSnapshotFrom(normalizeConfigSnapshot({ scheduler: { interval_minutes: 0 } }), deps);
    expect(settings.schedulerIntervalMinutesDraft).toBe(60);
  });

  it("canary level1 trigger mode and draft follow level1_interval_minutes", () => {
    const { deps, settings } = makeDeps();
    applyConfigSnapshotFrom(normalizeConfigSnapshot({ canary_ops: { level1_interval_minutes: 12 } }), deps);
    expect(settings.canaryLevel1TriggerMode).toBe("interval");
    expect(settings.canaryLevel1IntervalMinutes).toBe(12);
    expect(settings.canaryLevel1IntervalMinutesDraft).toBe(12);

    applyConfigSnapshotFrom(normalizeConfigSnapshot({ canary_ops: { level1_interval_minutes: 0 } }), deps);
    expect(settings.canaryLevel1TriggerMode).toBe("disabled");
    expect(settings.canaryLevel1IntervalMinutes).toBe(0);
    expect(settings.canaryLevel1IntervalMinutesDraft).toBe(12);

    settings.canaryLevel1IntervalMinutesDraft = 0;
    applyConfigSnapshotFrom(normalizeConfigSnapshot({ canary_ops: { level1_interval_minutes: 0 } }), deps);
    expect(settings.canaryLevel1IntervalMinutesDraft).toBe(5);
  });

  it("replaces sources and group ip mode, invokes dns hydration", () => {
    const { deps, sources, sourceGroupIPMode, applyDNSProvidersFromSnapshot } = makeDeps();
    const normalized = normalizeConfigSnapshot({
      source_ip_mode: "mcis",
      sources: [{ id: "s1", kind: "url", url: "https://a.example", enabled: true }],
    });
    applyConfigSnapshotFrom(normalized, deps);
    expect(sourceGroupIPMode.value).toBe("mcis");
    expect(sources.value).toHaveLength(1);
    expect(sources.value[0].id).toBe("s1");
    expect(applyDNSProvidersFromSnapshot).toHaveBeenCalledWith(normalized);
  });

  it("hydrates githubAPIBaseURL, update preferences, and preserves editing daily draft mode", () => {
    const { deps, settings } = makeDeps();
    settings.schedulerTriggerMode = "daily";
    settings.schedulerDailyTimes = "07:30";
    settings.canaryLevel2TriggerMode = "daily";
    settings.canaryLevel2DailyTimes = "08:00";

    applyConfigSnapshotFrom(
      normalizeConfigSnapshot({
        canary_ops: {
          enabled: true,
          level2_interval_minutes: 0,
          level2_daily_times: [],
          level3_interval_minutes: 0,
          level3_daily_times: [],
        },
        github: { api_base_url: "https://ghe.example.com/api/v3" },
        scheduler: { enabled: true, interval_minutes: 0, daily_times: [] },
        ui: { auto_check_updates: false, skipped_update_version: "2.4.1" },
      }),
      deps,
    );

    expect(settings.githubAPIBaseURL).toBe("https://ghe.example.com/api/v3");
    expect(settings.autoCheckUpdates).toBe(false);
    expect(settings.skippedUpdateVersion).toBe("2.4.1");
    expect(settings.schedulerTriggerMode).toBe("daily");
    expect(settings.schedulerDailyTimes).toBe("07:30");
    expect(settings.canaryLevel2TriggerMode).toBe("daily");
    expect(settings.canaryLevel2DailyTimes).toBe("08:00");
  });

  it("preserves unfinished second daily time draft when saved list matches current valid lines", () => {
    const { deps, settings } = makeDeps();
    settings.schedulerTriggerMode = "daily";
    settings.schedulerDailyTimes = "09:00\n18:";
    settings.canaryLevel2TriggerMode = "daily";
    settings.canaryLevel2DailyTimes = "06:00\n12:";

    applyConfigSnapshotFrom(
      normalizeConfigSnapshot({
        canary_ops: {
          enabled: true,
          level2_daily_times: ["06:00"],
          level3_daily_times: ["09:00"],
        },
        scheduler: { enabled: true, daily_times: ["09:00"] },
      }),
      deps,
    );

    expect(settings.schedulerDailyTimes).toBe("09:00\n18:");
    expect(settings.canaryLevel2DailyTimes).toBe("06:00\n12:");
  });

  it("hydrates all-zero canary schedule as disabled instead of rebounding to interval", () => {
    const { deps, settings } = makeDeps();
    expect(settings.schedulerTriggerMode).toBe("interval");

    applyConfigSnapshotFrom(
      normalizeConfigSnapshot({
        canary_ops: {
          enabled: true,
          level1_interval_minutes: 0,
          level2_interval_minutes: 0,
          level2_daily_times: [],
          level3_interval_minutes: 0,
          level3_daily_times: [],
        },
        scheduler: { enabled: true, interval_minutes: 0, daily_times: [] },
      }),
      deps,
    );

    expect(settings.canaryLevel1TriggerMode).toBe("disabled");
    expect(settings.canaryLevel2TriggerMode).toBe("disabled");
    expect(settings.schedulerTriggerMode).toBe("disabled");
    expect(settings.schedulerIntervalMinutes).toBe(0);
  });
});

describe("download speed capture gating", () => {
  it("captures when idle or not yet captured", () => {
    const { deps, captureDownloadSpeedTaskConfig } = makeDeps();
    applyConfigSnapshotFrom(normalizeConfigSnapshot({}), deps);
    expect(captureDownloadSpeedTaskConfig).toHaveBeenCalledTimes(1);
  });

  it("skips capture while task active and already captured", () => {
    const { deps, captureDownloadSpeedTaskConfig } = makeDeps({
      isTaskActive: () => true,
      isDownloadSpeedTaskConfigCaptured: () => true,
    });
    applyConfigSnapshotFrom(normalizeConfigSnapshot({}), deps);
    expect(captureDownloadSpeedTaskConfig).not.toHaveBeenCalled();
  });

  it("recaptures when task active but never captured", () => {
    const { deps, captureDownloadSpeedTaskConfig } = makeDeps({
      isTaskActive: () => true,
      isDownloadSpeedTaskConfigCaptured: () => false,
    });
    applyConfigSnapshotFrom(normalizeConfigSnapshot({}), deps);
    expect(captureDownloadSpeedTaskConfig).toHaveBeenCalledTimes(1);
  });
});
