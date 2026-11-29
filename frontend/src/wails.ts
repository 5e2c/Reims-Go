// Backend calls are the Wails-generated bindings (wailsjs/go/app/App). Only
// the calls whose results carry the unions or nil slices added in types.ts are
// re-typed here; everything else passes through unchanged.
import * as Go from '../wailsjs/go/app/App'
import { EventsOn } from '../wailsjs/runtime/runtime'
import type { AppState, CachedInstaller, DataRootChoice, LogEntry, RemoteRuntime, Task, VMAffinityStatus, VMAffinityUpdate } from './types'

export const api = {
  ...Go,
  GetState: Go.GetState as () => Promise<AppState>,
  GetTasks: Go.GetTasks as () => Promise<Task[]>,
  GetVMAffinity: Go.GetVMAffinity as (name: string) => Promise<VMAffinityStatus>,
  SetVMAffinity: Go.SetVMAffinity as (name: string, req: VMAffinityUpdate) => Promise<VMAffinityStatus>,
  ListInstallers: Go.ListInstallers as () => Promise<CachedInstaller[] | null>,
  ListRemoteRuntimes: Go.ListRemoteRuntimes as () => Promise<RemoteRuntime[] | null>,
  SuggestDataRoots: Go.SuggestDataRoots as () => Promise<DataRootChoice[] | null>,
}

export const events = {
  onTask: (cb: (task: Task) => void) => EventsOn('reims:task', cb),
  onStateChanged: (cb: () => void) => EventsOn('reims:state-changed', cb),
  onLog: (cb: (entry: LogEntry) => void) => EventsOn('reims:log', cb),
  // Tray menu (internal/app/app.go trayVMAction): "Show in Reims-Go" and "New VM…".
  onTraySelectVM: (cb: (name: string) => void) => EventsOn('reims:tray-select-vm', cb),
  onTrayNewVM: (cb: () => void) => EventsOn('reims:tray-new-vm', cb),
}
