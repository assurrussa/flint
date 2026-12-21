import type { Parameters } from './locale.ts'

interface Query {
  pattern: string
  elapsedMs: number
  slow: boolean
}

interface Table {
  key: string
  header: boolean
  footer: boolean
  sql?: { dialect?: string, elapsedMs: number, count: number, counted: boolean, countUnknown?: boolean, queries?: Query[] }
}

export interface Inspection {
  preparationMs: number
  header: boolean
  footer: boolean
  tables?: Table[]
}

const dialects: Record<string, string> = { sqlite: 'SQLite', postgres: 'PostgreSQL', mysql: 'MySQL', mariadb: 'MariaDB' }

type Translate = (message: string, parameters?: Parameters) => string

// Keep the shell report for custom pages, ambiguous selections and any
// layout that needs to show SQL without a footer.
export function resourceInspection(report: Inspection | undefined, key: string, language: string, t: Translate) {
  if (report?.tables?.length !== 1) return
  const table = report.tables[0]
  if (table.key !== key || table.header !== report.header || table.footer !== report.footer) return
  if (table.sql ? !table.footer : !table.header) return
  const view = inspectionView(report, table.footer ? 'footer' : 'header', language, t)
  return {
    source: report, preparation: view.preparation, table: view.tables[0],
    header: table.header, footer: !!table.sql,
  }
}

export type ResourceInspection = NonNullable<ReturnType<typeof resourceInspection>>

export function inspectionView(report: Inspection, position: 'header' | 'footer', language: string, t: Translate) {
  const duration = new Intl.NumberFormat(language, { maximumFractionDigits: 3 })
  const time = (n: number) => t('{duration} ms', { duration: duration.format(n) })
  const tables = (report.tables ?? []).filter(table => table[position] && (position === 'footer' || !table.footer))
  return {
    preparation: time(report.preparationMs),
    tables: tables.map(({ key, sql }) => ({
      key,
      engine: sql?.dialect && dialects[sql.dialect],
      total: sql && time(sql.elapsedMs),
      queries: sql?.queries?.map((query, index) => ({
        ...query, label: t('Query {number}', { number: index + 1 }), duration: time(query.elapsedMs),
      })),
      count: sql && t('Queries {count}', { count: sql.count }),
      counted: sql && (sql.countUnknown ? t('COUNT unknown') : sql.counted ? t('With COUNT') : t('Without COUNT')),
    })),
  }
}
