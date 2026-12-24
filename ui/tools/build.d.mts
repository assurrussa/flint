import type { UserConfig } from 'vite'

/** Default exports addressed by package specifiers or absolute paths.
 * Extension pages receive the same Shell as pages discovered in pagesDir. */
export interface FlintExtension {
  readonly id: string
  readonly fields?: Readonly<Record<string, string>>
  readonly pages?: Readonly<Record<string, string>>
  readonly slots?: Readonly<Record<string, string>>
  /** Localized package keys, e.g. { en: { 'catalog.name': 'Catalog' } }. */
  readonly messages?: Readonly<Record<string, Readonly<Record<string, string>>>>
}

export interface FlintBuildOptions {
  extensions?: readonly FlintExtension[]
  /** Explicit local replacements of installed package contributions only. */
  overrides?: Omit<FlintExtension, 'id'>
  entry?: string
  outDir?: string
  /** Path to the Vite hot file written during `vite` dev server runs. Defaults to `./hot`. */
  hotFile?: string | false
  /** Discover custom field editors (.tsx or .vue) relative to the Vite root as `app.field.<kebab>`. */
  fieldsDir?: string
  fields?: Record<string, string | false>
  /** Discover custom cell renderers (.tsx or .vue) relative to the Vite root as `app.cell.<kebab>`. */
  cellsDir?: string
  cells?: Record<string, string | false>
  /** Include the built-in Flint/UIGallery page in a custom client build. Defaults to false. */
  gallery?: boolean
  /** Discover .tsx or .vue pages relative to the Vite root. Explicit pages take precedence. */
  pagesDir?: string
  pages?: Record<string, string | false>
  /** Discover custom dashboard widgets (.tsx or .vue) relative to the Vite root as `app.widget.<kebab>`. */
  widgetsDir?: string
  slots?: Record<string, string | false>
}

export function flintBuild(client: 'react' | 'vue', options?: FlintBuildOptions): Promise<UserConfig>
