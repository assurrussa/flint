import type { UserConfig } from 'vite'

export interface FlintBuildOptions {
  entry?: string
  outDir?: string
  fields?: Record<string, string>
  /** Discover .tsx or .vue pages relative to the Vite root. Explicit pages take precedence. */
  pagesDir?: string
  pages?: Record<string, string | false>
  slots?: Record<string, string | false>
}

export function flintBuild(client: 'react' | 'vue', options?: FlintBuildOptions): Promise<UserConfig>
