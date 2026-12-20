import { defineAsyncComponent } from "vue";

// 视图分包：首屏只解析看板，其余视图按需加载并在空闲时预取，避免一次解析全部模板。
export const dnsViewImport = () => import("../views/DnsView.vue");
export const resultsViewImport = () => import("../views/ResultsView.vue");
export const settingsViewImport = () => import("../views/SettingsView.vue");
export const sourcesViewImport = () => import("../views/SourcesView.vue");
export const DnsView = defineAsyncComponent(dnsViewImport);
export const ResultsView = defineAsyncComponent(resultsViewImport);
export const SettingsView = defineAsyncComponent(settingsViewImport);
export const SourcesView = defineAsyncComponent(sourcesViewImport);
