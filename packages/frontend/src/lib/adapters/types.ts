import type { CommandResult, PathSelectionPayload, ProbeEventEnvelope } from "../bridge/types";

export type BridgeMode = "native" | "wails" | "webui";
export type PlatformMethodName = "GetAppInfo" | "CheckForUpdates" | "DownloadAndInstallUpdate";

export interface ProbeEventTransportDriftInfo {
  closed?: boolean;
}

export interface ProbeEventSubscriptionOptions {
  onEvent: (event: ProbeEventEnvelope) => void;
  onTransportDrift?: (info?: ProbeEventTransportDriftInfo) => void;
  onTransportOpen?: () => void;
}

export interface WindowControls {
  isAvailable: () => boolean;
  center: () => Promise<void> | void;
  getSize: () => Promise<{ h: number; w: number }>;
  isMaximised: () => Promise<boolean>;
  maximise: () => Promise<void> | void;
  minimise: () => Promise<void> | void;
  quit: () => Promise<void> | void;
  setSize: (width: number, height: number) => Promise<void> | void;
  toggleMaximise: () => Promise<unknown>;
  unfullscreen: () => Promise<void> | void;
  unmaximise: () => Promise<void> | void;
}

export interface DesktopPlatformCapabilities {
  readonly windowControls: WindowControls;
  subscribeDroppedSources(handler: () => void): () => void;
  onRuntimeReady(handler: () => void): () => void;
}

export interface NativePlatformCapabilities {
  invokeCommand<T = unknown>(method: string, args: unknown[] | null, code: string, unsupportedMessage: string): Promise<CommandResult<T | null>>;
  setBackIntercept?(enabled: boolean): Promise<void>;
  setIdleTimerDisabled?(enabled: boolean): Promise<void>;
  setLanguage?(locale: string): Promise<void>;
  setSurfaceTheme(dark: boolean, followSystem?: boolean): Promise<void>;
  showNotification(title: string, body: string): Promise<CommandResult<unknown>>;
}

export interface PlatformAdapter {
  readonly mode: BridgeMode;
  invokeCore<T = unknown>(command: string, payloadJSON: string): Promise<CommandResult<T>>;
  invokePlatform<T = unknown>(method: PlatformMethodName, payload?: Record<string, unknown>): Promise<CommandResult<T>>;
  subscribeProbeEvents(options: ProbeEventSubscriptionOptions): Promise<() => void>;
  selectPath(payload: Record<string, unknown>): Promise<CommandResult<PathSelectionPayload>>;
  openPath(targetPath: string): Promise<void>;
  openLogDirectory(payload: Record<string, unknown>): Promise<CommandResult<unknown>>;
  openReleasePage(): Promise<CommandResult<unknown>>;
  consumeDroppedSources(): Promise<CommandResult<{ paths: string[] }>>;
  getEventSubscriptionKey?(): Promise<string>;
  resetEventCursor?(): void;
  downloadExportedFile?(fileName: string, content: string, encoding: "utf8" | "base64", mimeType: string): void;
  setSessionRefreshHandler?(handler: (() => Promise<void>) | null): void;
  setTokenPromptHandler?(handler: (() => Promise<string | null>) | null): void;
  getSystemDarkMode?(): Promise<boolean | null>;
  subscribeSystemTheme?(handler: (dark: boolean) => void): () => void;
  readonly desktop?: DesktopPlatformCapabilities;
  readonly native?: NativePlatformCapabilities;
}
