// The server states facts as codes with values; the page says them in the
// reader's language.
import { formatDateTime, i18n, t } from './i18n'

export interface Finding { status: 'ok' | 'problem' | 'unknown' | 'info'; code: string; params?: Record<string, string>; fix?: string }
export interface Fact extends Finding { n: number; tool: string }

export const marks = { ok: '✓', problem: '✗', unknown: '?', info: '•' }

// Typed plainly: vue-i18n's own type is too deep for the checker here.
const known = i18n.global.te as (key: string) => boolean

// A fact from a check and one from a tool are worded apart.
export function factText(f: Finding, from: 'aiCheck' | 'aiThink' = 'aiCheck'): string {
  const params = { ...f.params }
  for (const key of ['status', 'schedule', 'destination', 'part', 'names']) {
    const word = `${from}.value.${params[key]?.replace(/ /g, '_')}`
    if (params[key] && known(word)) params[key] = t(word)
  }
  for (const key of ['at', 'when', 'since', 'until']) {
    if (params[key] && !Number.isNaN(Date.parse(params[key]))) params[key] = formatDateTime(params[key])
  }
  return t(`${from}.find.${f.code}`, params)
}
