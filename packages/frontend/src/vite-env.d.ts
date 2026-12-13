/// <reference types="vite/client" />

declare module "*.vue" {
  import type { DefineVaporComponent } from "vue";
  const component: DefineVaporComponent<Record<string, any>>;
  export default component;
}

interface AppTechStackInfo {
  agp: string;
  androidMinSdk: string;
  androidTargetSdk: string;
  capacitorAndroid: string;
  capacitorCore: string;
  capacitorIos: string;
  go: string;
  kotlin: string;
  mobileShellLabel: string;
  motionV: string;
  phosphorIcons: string;
  quicGo: string;
  sqlite: string;
  tailwindcss: string;
  typescript: string;
  vite: string;
  vue: string;
  vueTsc: string;
  wails: string;
}

declare const __APP_TECH_STACK__: AppTechStackInfo;
