import type { UserConfig } from 'vite'

export interface FlintBuildOptions {
  entry?: string
  outDir?: string
  fields?: Record<string, string>
}

export function flintBuild(client: 'react' | 'vue', options?: FlintBuildOptions): Promise<UserConfig>
