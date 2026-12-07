export type MonitorCell = {
  text?: string
  key?: string
  url?: string
  time?: string
  tone?: string
  note?: MonitorCell
}

export type MonitorScreen = {
  title: MonitorCell
  description: string
  columns: string[]
  rows: MonitorCell[][]
  empty?: string
  links?: MonitorCell[]
  highlights?: MonitorCell[]
}

export function cellLabel(cell: MonitorCell, t: (key: string) => string) {
  return [cell.key && t(cell.key), cell.text].filter(Boolean).join(': ')
}
