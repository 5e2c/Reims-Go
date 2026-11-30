import { useEffect, useState } from 'react'
import { VMStats } from '../types'
import { api } from '../wails'

// Shared VM stats poller (stats_flow.go). Components that show stats
// subscribe with useVMStats, so a tick re-renders only them, not the whole
// App. One timer per VM however many subscribe; it pauses while the window
// is hidden and samples once on return.

const RUNNING_MS = 3000
// A stopped VM only changes disk usage, so it is sampled rarely.
const STOPPED_MS = 30000

interface Entry {
  subs: Set<(s: VMStats) => void>
  running: boolean
  last: VMStats | null
  timer?: number
  seq: number
  appliedSeq: number
}

const entries = new Map<string, Entry>()

function sample(name: string, entryRef: Entry) {
  if (entries.get(name) !== entryRef) return
  const reqSeq = ++entryRef.seq
  api.GetVMStats(name)
    .then((s) => {
      if (entries.get(name) !== entryRef) return
      if (reqSeq <= entryRef.appliedSeq) return
      entryRef.appliedSeq = reqSeq
      entryRef.last = s
      entryRef.subs.forEach((f) => f(s))
    })
    .catch(() => {})
}

function schedule(name: string, e: Entry) {
  if (e.timer) window.clearInterval(e.timer)
  e.timer = undefined
  if (document.hidden || e.subs.size === 0) return
  e.timer = window.setInterval(() => sample(name, e), e.running ? RUNNING_MS : STOPPED_MS)
}

if (typeof document !== 'undefined') {
  document.addEventListener('visibilitychange', () => {
    entries.forEach((e, name) => {
      if (!document.hidden && e.subs.size > 0) sample(name, e)
      schedule(name, e)
    })
  })
}

/** Latest stats seen for a VM, without subscribing (e.g. when a dialog opens). */
export function latestVMStats(name: string | undefined | null): VMStats | null {
  return name ? entries.get(name)?.last ?? null : null
}

/** Immediately patch cached stats (if any) and re-sample a VM's stats. */
export function refreshVMStats(name: string, patch?: Partial<VMStats>) {
  const e = entries.get(name)
  if (!e) return
  // Invalidate any in-flight samples started before this refresh/patch.
  e.appliedSeq = ++e.seq
  if (patch && e.last) {
    e.last = { ...e.last, ...patch }
    e.subs.forEach((f) => f(e.last!))
  }
  sample(name, e)
}

/** Re-sample all currently subscribed VMs (e.g. after a tray-triggered state change). */
export function refreshSubscribedVMStats() {
  entries.forEach((e, name) => {
    if (e.subs.size > 0) {
      e.appliedSeq = ++e.seq
      sample(name, e)
    }
  })
}

/** Live stats for one VM; `running` picks the sampling rate. Null name: none. */
export function useVMStats(name: string | null, running: boolean): VMStats | null {
  const [stats, setStats] = useState<VMStats | null>(() => latestVMStats(name))

  useEffect(() => {
    if (!name) { setStats(null); return }
    let e = entries.get(name)
    if (!e) {
      e = { subs: new Set(), running, last: null, seq: 0, appliedSeq: 0 }
      entries.set(name, e)
    }
    setStats(e.last)
    const sub = (s: VMStats) => setStats(s)
    e.subs.add(sub)
    // A state change (start/stop) samples at once and re-paces the timer.
    if (e.running !== running) {
      e.running = running
      e.appliedSeq = ++e.seq
    }
    sample(name, e)
    schedule(name, e)
    return () => {
      const cur = entries.get(name)
      if (!cur || cur !== e) return
      cur.subs.delete(sub)
      if (cur.subs.size === 0) {
        if (cur.timer) window.clearInterval(cur.timer)
        entries.delete(name)
      }
    }
  }, [name, running])

  return stats
}
