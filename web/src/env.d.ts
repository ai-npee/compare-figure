/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** Base path for console API calls. Defaults to `/api` (same-origin). */
  readonly VITE_API_BASE?: string
  /** Dev-only proxy target for `/api`. Not used by the built bundle. */
  readonly VITE_API_TARGET?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}
