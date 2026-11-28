import { LogEntry } from '../types'

export type LogLevel = 'info' | 'warn' | 'error'

export interface LogLine extends LogEntry {
  id: number
  level: LogLevel
  /** Set on progress lines ("… 45% of 11 MB"); lines with the same key collapse into one. */
  progressKey?: string
  percent?: number
}

export const MAX_LOG_LINES = 2000

// Upstream reims-ctl prints download progress as "<label>: N% of <size>" — one
// line per percent. The exact source line upstream is unverified
// (docs/ui-redesign.md §6 B1); until structured task events exist, collapse
// those lines client-side.
const PROGRESS_RE = /^(.*?)[:\s]\s*(\d{1,3}(?:\.\d+)?)%\s+of\s+.+$/i
const ERROR_RE = /\b(error|failed|fatal|panic)\b/i
const WARN_RE = /\bwarn(ing)?\b/i

let nextId = 1

export function classify(entry: LogEntry): LogLine {
  const line: LogLine = { ...entry, id: nextId++, level: 'info' }
  if (ERROR_RE.test(entry.line)) line.level = 'error'
  else if (WARN_RE.test(entry.line)) line.level = 'warn'
  const m = PROGRESS_RE.exec(entry.line)
  if (m) {
    line.progressKey = `${entry.source}|${m[1].trim()}`
    line.percent = Math.min(100, Number(m[2]))
  }
  return line
}

/** Append, collapsing consecutive progress lines for the same task into one. */
export function appendLog(prev: LogLine[], entry: LogEntry): LogLine[] {
  const line = classify(entry)
  const last = prev[prev.length - 1]
  if (line.progressKey && last?.progressKey === line.progressKey) {
    return [...prev.slice(0, -1), { ...line, id: last.id }]
  }
  const next = [...prev, line]
  return next.length > MAX_LOG_LINES ? next.slice(next.length - MAX_LOG_LINES) : next
}

/** The task in flight, if the newest line is unfinished progress. */
export function activeProgress(lines: LogLine[]): { label: string; percent: number; source: string } | null {
  const last = lines[lines.length - 1]
  if (!last?.progressKey || last.percent === undefined || last.percent >= 100) return null
  const label = last.progressKey.slice(last.progressKey.indexOf('|') + 1)
  // Drop a leading "<vm>:" that duplicates the source.
  const clean = label.startsWith(`${last.source}:`) ? label.slice(last.source.length + 1).trim() : label
  return { label: clean, percent: last.percent, source: last.source }
}
