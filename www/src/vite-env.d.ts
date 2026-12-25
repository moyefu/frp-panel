/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_BUILD_REPO_URL?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}
