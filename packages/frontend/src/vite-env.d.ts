/// <reference types="vite/client" />

declare module "*.vue" {
  import type { DefineVaporComponent } from "vue";
  const component: DefineVaporComponent<Record<string, any>>;
  export default component;
}
