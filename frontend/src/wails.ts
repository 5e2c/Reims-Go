// Backend calls are the Wails-generated bindings (wailsjs/go/app/App). Only
// the calls whose results carry the unions or nil slices added in types.ts are
// re-typed here; everything else passes through unchanged.
import * as Go from '../wailsjs/go/app/App'
import { EventsOn } from '../wailsjs/runtime/runtime'
import type { AppState, CachedInstaller, DataRootChoice, LogEntry, RemoteRuntime, Task } from './types'

export const api = {
  ...Go,
  GetState: Go.GetState as () => Promise<AppState>,
  GetTasks: Go.GetTasks as () => Promise<Task[]>,
  ListInstallers: Go.ListInstallers as () => Promise<CachedInstaller[] | null>,
  ListRemoteRuntimes: Go.ListRemoteRuntimes as () => Promise<RemoteRuntime[] | null>,
  SuggestDataRoots: Go.SuggestDataRoots as () => Promise<DataRootChoice[] | null>,
}

export const events = {
  onTask: (cb: (task: Task) => void) => EventsOn('reims:task', cb),
  onStateChanged: (cb: () => void) => EventsOn('reims:state-changed', cb),
  onLog: (cb: (entry: LogEntry) => void) => EventsOn('reims:log', cb),
}

/**
 * Calls a newer backend adds (FocusVMWindow, CopyVMScreenshot). Looked up at
 * run time so the UI offers them only when the running backend has them;
 * undefined otherwise.
 */
type OptionalCalls = {
  FocusVMWindow: (name: string) => Promise<void>
  CopyVMScreenshot: (name: string) => Promise<void>
}
export function optionalApi<K extends keyof OptionalCalls>(key: K): OptionalCalls[K] | undefined {
  const fn = (window as unknown as { go?: { app?: { App?: Record<string, unknown> } } }).go?.app?.App?.[key]
  return typeof fn === 'function' ? (fn as OptionalCalls[K]) : undefined
}
