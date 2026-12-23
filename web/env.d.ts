/// <reference types="vite/client" />

declare module '*.vue' {
  import type { DefineComponent } from 'vue';
  const component: DefineComponent<{}, {}, any>;
  export default component;
}

declare module 'turndown';

/** 由 vite.config.ts 从 server/version/VERSION 编译期注入 */
declare const __NVS_VERSION__: string;
