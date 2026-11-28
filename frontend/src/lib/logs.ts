import { LogEntry } from '../types'

export type LogLevel = 'info' | 'warn' | 'error'

export interface LogLine extends LogEntry {
  id: number
  level: LogLevel
}

export const MAX_LOG_LINES = 2000

// Progress no longer reaches the log: the backend turns it into tasks
// (tasks.go, "reims:task"). Levels are still guessed from the text until the
// backend tags them (docs/ui-redesign.md §6 B2).
const ERROR_RE = /\b(error|failed|fatal|panic)\b/i
const WARN_RE = /\bwarn(ing)?\b/i

let nextId = 1

export function classify(entry: LogEntry): LogLine {
  const level: LogLevel = ERROR_RE.test(entry.line) ? 'error' : WARN_RE.test(entry.line) ? 'warn' : 'info'
  return { ...entry, id: nextId++, level }
}

export function appendLog(prev: LogLine[], entry: LogEntry): LogLine[] {
  const next = [...prev, classify(entry)]
  return next.length > MAX_LOG_LINES ? next.slice(next.length - MAX_LOG_LINES) : next
}
