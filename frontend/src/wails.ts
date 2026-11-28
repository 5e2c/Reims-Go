import {
  AppState,
  AppUpdateInfo,
  CachedInstaller,
  DataRootCheck,
  DataRootChoice,
  DiskCompactResult,
  DiskResizeResult,
  RemoteRuntime,
  Release,
  Task,
  CreateOpts,
  InstalledRuntime,
  LogEntry,
  SetOpts,
  ValidationIssue,
  VMDetail,
  VMStats,
  VMThumbnail,
} from './types'

declare global {
  interface Window {
    go?: {
      main?: {
        App?: {
          GetState(): Promise<AppState>
          GetVMDetail(name: string): Promise<VMDetail>
          SetLocale(locale: string): Promise<void>
          SetAutoPinPCores(enabled: boolean): Promise<void>
          SetMinimizeToTray(enabled: boolean): Promise<void>
          RequestClose(): Promise<void>
          QuitApp(): Promise<void>
          ShowMainWindow(): Promise<void>
          SetDataRoot(dir: string): Promise<void>
          PickDirectory(title: string): Promise<string>
          PickFile(title: string, pattern: string): Promise<string>
          EnableWHPX(): Promise<void>
          InstallRuntimeArchive(path: string): Promise<InstalledRuntime>
          UseRuntime(commit: string): Promise<void>
          ValidateCreate(opts: CreateOpts): Promise<ValidationIssue[]>
          PreviewCreate(opts: CreateOpts): Promise<string>
          CreateVM(opts: CreateOpts): Promise<void>
          ValidateSet(opts: SetOpts): Promise<ValidationIssue[]>
          ApplyVMSettings(opts: SetOpts): Promise<void>
          StartVM(name: string): Promise<void>
          StopVM(name: string, force: boolean): Promise<void>
          RestartVM(name: string): Promise<void>
          EjectInstaller(name: string): Promise<void>
          DeleteVM(name: string, keepFiles: boolean): Promise<void>
          ReadVMLogs(name: string, serial: boolean): Promise<string>
          OpenVMFolder(name: string): Promise<void>
          FinishInstall(name: string): Promise<void>
          EnterRecovery(name: string): Promise<void>
          AttachInstaller(name: string, installerPath: string): Promise<string>
          DownloadAndAttachOnlineRecovery(name: string, version: string): Promise<string>
          AttachGuestTools(name: string): Promise<void>
          DetachGuestTools(name: string): Promise<void>
          OpenSharedFolder(name: string): Promise<void>
          SetGuestPreventSleep(name: string, enabled: boolean): Promise<void>
          DeliverFileToGuest(name: string): Promise<string>
          GetVMStats(name: string): Promise<VMStats>
          GetVMThumbnail(name: string): Promise<VMThumbnail>
          ToggleBorderless(name: string, enabled: boolean): Promise<void>
          UpgradeDiskToNVMe(name: string): Promise<void>
          ResizeVMDisk(name: string, newSize: string): Promise<DiskResizeResult>
          CompactVMDisk(name: string): Promise<DiskCompactResult>
          ExportDiagnostics(name: string): Promise<string>
          CloneVMCoW(sourceName: string, cloneName: string): Promise<void>
          TypeText(name: string, text: string): Promise<number>
          TypeClipboard(name: string): Promise<number>
          GetTasks(): Promise<Task[]>
          CancelTask(id: string): Promise<void>
          DismissTask(id: string): Promise<void>
          ListOfflineReleases(): Promise<Release[]>
          DownloadInstaller(version: string): Promise<string>
          ListInstallers(): Promise<CachedInstaller[] | null>
          DeleteInstaller(name: string): Promise<void>
          SuggestDataRoots(): Promise<DataRootChoice[] | null>
          CheckDataRoot(dir: string): Promise<DataRootCheck>
          CompleteSetup(dir: string): Promise<void>
          ListRemoteRuntimes(): Promise<RemoteRuntime[] | null>
          SetRuntimeChannel(channel: string): Promise<void>
          InstallRuntimeOnline(commit: string): Promise<string>
          CheckAppUpdate(force: boolean): Promise<AppUpdateInfo>
          OpenURL(url: string): Promise<void>
        }
      }
    }
    runtime?: {
      EventsOn(event: string, cb: (...args: any[]) => void): () => void
      WindowMinimise(): void
      WindowToggleMaximise(): void
      Quit(): void
    }
  }
}

function app() {
  const api = window.go?.main?.App
  if (!api) {
    throw new Error('Wails backend not attached')
  }
  return api
}

export const backend = {
  getState: () => app().GetState(),
  getVMDetail: (name: string) => app().GetVMDetail(name),
  setLocale: (locale: string) => app().SetLocale(locale),
  setAutoPinPCores: (enabled: boolean) => app().SetAutoPinPCores(enabled),
  setMinimizeToTray: (enabled: boolean) => app().SetMinimizeToTray(enabled),
  requestClose: () => app().RequestClose(),
  quitApp: () => app().QuitApp(),
  showMainWindow: () => app().ShowMainWindow(),
  setDataRoot: (dir: string) => app().SetDataRoot(dir),
  pickDirectory: (title: string) => app().PickDirectory(title),
  pickFile: (title: string, pattern: string) => app().PickFile(title, pattern),
  enableWHPX: () => app().EnableWHPX(),
  installRuntimeArchive: (path: string) => app().InstallRuntimeArchive(path),
  useRuntime: (commit: string) => app().UseRuntime(commit),
  validateCreate: (opts: CreateOpts) => app().ValidateCreate(opts),
  previewCreate: (opts: CreateOpts) => app().PreviewCreate(opts),
  createVM: (opts: CreateOpts) => app().CreateVM(opts),
  validateSet: (opts: SetOpts) => app().ValidateSet(opts),
  applyVMSettings: (opts: SetOpts) => app().ApplyVMSettings(opts),
  startVM: (name: string) => app().StartVM(name),
  stopVM: (name: string, force: boolean) => app().StopVM(name, force),
  restartVM: (name: string) => app().RestartVM(name),
  ejectInstaller: (name: string) => app().EjectInstaller(name),
  deleteVM: (name: string, keepFiles: boolean) => app().DeleteVM(name, keepFiles),
  readVMLogs: (name: string, serial: boolean) => app().ReadVMLogs(name, serial),
  openVMFolder: (name: string) => app().OpenVMFolder(name),
  finishInstall: (name: string) => app().FinishInstall(name),
  enterRecovery: (name: string) => app().EnterRecovery(name),
  attachInstaller: (name: string, installerPath = '') => app().AttachInstaller(name, installerPath),
  downloadAndAttachOnlineRecovery: (name: string, version = 'latest') => app().DownloadAndAttachOnlineRecovery(name, version),
  attachGuestTools: (name: string) => app().AttachGuestTools(name),
  detachGuestTools: (name: string) => app().DetachGuestTools(name),
  openSharedFolder: (name: string) => app().OpenSharedFolder(name),
  setGuestPreventSleep: (name: string, enabled: boolean) => app().SetGuestPreventSleep(name, enabled),
  deliverFileToGuest: (name: string) => app().DeliverFileToGuest(name),
  getVMStats: (name: string) => app().GetVMStats(name),
  getVMThumbnail: (name: string) => app().GetVMThumbnail(name),
  toggleBorderless: (name: string, enabled: boolean) => app().ToggleBorderless(name, enabled),
  upgradeDiskToNVMe: (name: string) => app().UpgradeDiskToNVMe(name),
  resizeVMDisk: (name: string, newSize: string) => app().ResizeVMDisk(name, newSize),
  compactVMDisk: (name: string) => app().CompactVMDisk(name),
  exportDiagnostics: (name: string) => app().ExportDiagnostics(name),
  cloneVMCoW: (sourceName: string, cloneName: string) => app().CloneVMCoW(sourceName, cloneName),
  typeText: (name: string, text: string) => app().TypeText(name, text),
  typeClipboard: (name: string) => app().TypeClipboard(name),
  getTasks: () => app().GetTasks(),
  cancelTask: (id: string) => app().CancelTask(id),
  dismissTask: (id: string) => app().DismissTask(id),
  listOfflineReleases: () => app().ListOfflineReleases(),
  downloadInstaller: (version: string) => app().DownloadInstaller(version),
  listInstallers: () => app().ListInstallers(),
  deleteInstaller: (name: string) => app().DeleteInstaller(name),
  suggestDataRoots: () => app().SuggestDataRoots(),
  checkDataRoot: (dir: string) => app().CheckDataRoot(dir),
  completeSetup: (dir: string) => app().CompleteSetup(dir),
  listRemoteRuntimes: () => app().ListRemoteRuntimes(),
  setRuntimeChannel: (channel: string) => app().SetRuntimeChannel(channel),
  installRuntimeOnline: (commit: string) => app().InstallRuntimeOnline(commit),
  checkAppUpdate: (force = false) => app().CheckAppUpdate(force),
  openURL: (url: string) => app().OpenURL(url),
  onTask: (cb: (task: Task) => void) => window.runtime?.EventsOn('reims:task', cb) ?? (() => {}),
  onStateChanged: (cb: () => void) => window.runtime?.EventsOn('reims:state-changed', cb) ?? (() => {}),
  onLog: (cb: (entry: LogEntry) => void) => window.runtime?.EventsOn('reims:log', cb) ?? (() => {}),
  winMinimise: () => window.runtime?.WindowMinimise(),
  winToggleMaximise: () => window.runtime?.WindowToggleMaximise(),
  winQuit: () => window.runtime?.Quit(),
}
