import type { AppRuntime } from "./appContext";
import { useAppCoreServices } from "./useAppCoreServices";
import { useAppPlatformServices } from "./useAppPlatformServices";
import { useAppFeatureServices } from "./useAppFeatureServices";
import { useAppEventPipeline } from "./useAppEventPipeline";
import { useAppLifecycle } from "./useAppLifecycle";

export function useAppRuntime(): AppRuntime {
  const runtime: AppRuntime = {};
  useAppCoreServices(runtime);
  useAppPlatformServices(runtime);
  useAppFeatureServices(runtime);
  useAppEventPipeline(runtime);
  useAppLifecycle(runtime);
  return runtime;
}
