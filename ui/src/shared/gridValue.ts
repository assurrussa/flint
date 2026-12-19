import { translate, type Language } from './locale.ts'
import { formatDateTimeDisplay } from './temporal.ts'

const amounts = new Map<string, Intl.NumberFormat>()

// Keep integer minor units exact even above Number.MAX_SAFE_INTEGER.
function money(value: string, currency: string, language: Language, fractionDigits?: number) {
  const key = language + currency + (fractionDigits ?? '')
  const format = amounts.get(key) ?? new Intl.NumberFormat(language, {
    style: 'currency', currency, minimumFractionDigits: fractionDigits, maximumFractionDigits: fractionDigits,
  })
  amounts.set(key, format)
  const digits = format.resolvedOptions().maximumFractionDigits ?? 2
  const units = BigInt(value)
  const scale = 10n ** BigInt(digits)
  const whole = units / scale
  const fraction = ((units < 0n ? -units : units) % scale).toString().padStart(digits, '0')
  return format.formatToParts(units < 0n && whole === 0n ? -0 : whole)
    .map(part => part.type === 'fraction' ? fraction : part.value).join('')
}

export function display(value: unknown, language: Language = 'en', currency?: string, fractionDigits?: number, kind?: string) {
  if (value === null || value === undefined || value === '') return '—'
  if (Array.isArray(value)) {
    if (!value.length) return '—'
    if (value.every(item => typeof item === 'string' || typeof item === 'number' || typeof item === 'boolean')) {
      return value.join(', ')
    }
    return JSON.stringify(value)
  }
  if (typeof value === 'object') return JSON.stringify(value)
  if (typeof value === 'boolean') return translate(language, value ? 'Yes' : 'No')
  if ((kind === 'datetime' || kind === 'timestamp') && typeof value === 'string') {
    return formatDateTimeDisplay(value, language, kind === 'timestamp' ? 'medium' : 'short')
  }
  if (currency && /^[A-Z]{3}$/.test(currency) && /^-?\d+$/.test(String(value))) return money(String(value), currency, language, fractionDigits)
  return String(value)
}
