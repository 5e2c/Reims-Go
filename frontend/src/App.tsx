import { Minus, Moon, Square, Sun, X } from 'lucide-react'
import React, { useCallback, useEffect, useRef, useState } from 'react'
import { CreateWizard, WizardDraft } from './components/CreateWizard'
import { DeleteDialog } from './components/DeleteDialog'
import { CloneDialog } from './components/CloneDialog'
import { OnlineRecoveryDialog } from './components/OnlineRecoveryDialog'
import { HostView } from './components/HostView'
import { LogPanel, LogTab } from './components/LogPanel'
import { SettingsModal } from './components/SettingsModal'
import { Setup } from './components/Setup'
import { HOST_ID, INSTALLERS_ID, Sidebar } from './components/Sidebar'
import { InstallersPage } from './components/InstallersPage'
import { VMAction, VMPage } from './components/VMPage'
import { I18nKey, t } from './i18n'
import { defaultGuestLang, recommendedMemoryGB, recommendedResolution } from './lib/format'
import { LogLine, appendLog } from './lib/logs'
import { currentTask, upsertTask } from './lib/tasks'
import { AppState, CachedInstaller, CreateOpts, Locale, Task, VMDetail, VMStats } from './types'
import { TooltipProvider } from './ui/controls'
import { Toaster, useToasts } from './ui/toast'
import { backend } from './wails'

const errText = (e: unknown) => String(e).replace(/^Error:\s*/, '')

const failKey: Record<VMAction, I18nKey> = {
  start: 'failStart',
  stop: 'failStop',
  forceStop: 'failStop',
  restart: 'failRestart',
  eject: 'failEject',
  finishInstall: 'failFinishInstall',
  enterRecovery: 'failEnterRecovery',
  attachInstaller: 'failAttachInstaller',
  attachGuestTools: 'failGuestTools',
  detachGuestTools: 'failGuestTools',
  openSharedFolder: 'failOpenFolder',
  upgradeNVMe: 'failUpgradeNVMe',
  exportDiagnostics: 'failExportDiagnostics',
  cloneVM: 'failCloneVM',
  type: 'failType',
  delete: 'failDelete',
  openFolder: 'failOpenFolder',
}

export const App: React.FC = () => {
  const [state, setState] = useState<AppState | null>(null)
  const [selected, setSelected] = useState<string>(HOST_ID)
  const [detail, setDetail] = useState<VMDetail | null>(null)
  const [vmStats, setVmStats] = useState<VMStats | null>(null)
  const [showWizard, setShowWizard] = useState(false)
  const [wizardDraft, setWizardDraft] = useState<WizardDraft | null>(null)
  const [showSettings, setShowSettings] = useState(false)
  const [deleteTarget, setDeleteTarget] = useState<string | null>(null)
  const [cloneSource, setCloneSource] = useState<string | null>(null)
  const [onlineRecoveryTarget, setOnlineRecoveryTarget] = useState<string | null>(null)
  const [busy, setBusy] = useState<Record<string, VMAction>>({})
  const [loadError, setLoadError] = useState('')
  const [theme, setTheme] = useState<'light' | 'dark'>(() => {
    try { return localStorage.getItem('reims-go-theme') === 'dark' ? 'dark' : 'light' } catch { return 'light' }
  })

  useEffect(() => {
    document.documentElement.dataset.theme = theme
    try { localStorage.setItem('reims-go-theme', theme) } catch {}
  }, [theme])

  const [logsOpen, setLogsOpen] = useState(false)
  const [logTab, setLogTab] = useState<LogTab>('app')
  const [logLines, setLogLines] = useState<LogLine[]>([])
  const [serialLog, setSerialLog] = useState('')
  const [qemuLog, setQemuLog] = useState('')
  const [unseenErrors, setUnseenErrors] = useState(0)
  const logsOpenRef = useRef(logsOpen)
  logsOpenRef.current = logsOpen
  const [taskMap, setTaskMap] = useState<Record<string, Task>>({})
  const onTaskRef = useRef<(task: Task) => void>(() => {})
  const notifiedTasks = useRef(new Set<string>())
  const [setupStage, setSetupStage] = useState<'folder' | 'runtime' | null>(null)

  const toasts = useToasts()

  const refresh = useCallback(async () => {
    try {
      const s = await backend.getState()
      setState(s)
      setLoadError('')
      setSelected((cur) => {
        if (cur === HOST_ID || cur === INSTALLERS_ID) return cur
        if ((s.vms ?? []).some((v) => v.name === cur)) return cur
        return s.vms && s.vms.length > 0 ? s.vms[0].name : HOST_ID
      })
    } catch (e) {
      setLoadError(errText(e))
    }
  }, [])

  useEffect(() => {
    refresh()
    const offState = backend.onStateChanged(() => { refresh() })
    // Logs never pop the panel open (docs/ui-redesign.md §5.2); errors only bump a badge.
    const offLog = backend.onLog((entry) => {
      setLogLines((prev) => {
        const next = appendLog(prev, entry)
        const last = next[next.length - 1]
        if (!logsOpenRef.current && last.level === 'error' && last !== prev[prev.length - 1]) {
          setUnseenErrors((n) => n + 1)
        }
        return next
      })
    })
    // Tasks (docs/ui-redesign.md §6 B1): seed from the backend, then follow events.
    backend.getTasks().then((list) => {
      setTaskMap((prev) => (list ?? []).reduce(upsertTask, prev))
    }).catch(() => {})
    const offTask = backend.onTask((task) => onTaskRef.current(task))
    return () => { offState(); offLog(); offTask() }
  }, [refresh])

  const vms = state?.vms ?? []
  const selectedVM = selected !== HOST_ID ? vms.find((v) => v.name === selected) : undefined

  useEffect(() => {
    if (!selectedVM) { setDetail(null); setVmStats(null); return }
    backend.getVMDetail(selectedVM.name).then(setDetail).catch(() => setDetail(null))
  }, [selectedVM?.name, state])

  useEffect(() => {
    if (!selectedVM) { setVmStats(null); return }
    let live = true
    const vmName = selectedVM.name
    const sample = () => {
      backend.getVMStats(vmName).then((st) => { if (live) setVmStats(st) }).catch(() => {})
    }
    sample()
    const timer = window.setInterval(sample, 3000)
    return () => { live = false; window.clearInterval(timer) }
  }, [selectedVM?.name, selectedVM?.state])

  const locale: Locale = state?.config.locale ?? 'zh-CN'
  const tr = (k: I18nKey, v?: Record<string, string | number>) => t(locale, k, v)
  const effectiveState = selectedVM ? (state?.transitions[selectedVM.name] ?? selectedVM.state) : ''
  const pending = selectedVM ? (state?.pending_changes[selectedVM.name] ?? []) : []
  const hostReady = !!state && state.host.whpx === 'ready' && !!state.active_runtime

  onTaskRef.current = (task: Task) => {
    // Toast once per finished download; only live events reach here, not the seed list.
    const notify = task.kind === 'installer-download' || task.kind === 'recovery-download' || task.kind === 'runtime-install'
    if (task.status !== 'running' && notify && !notifiedTasks.current.has(task.id)) {
      notifiedTasks.current.add(task.id)
      const isRuntime = task.kind === 'runtime-install'
      const isRecovery = task.kind === 'recovery-download'
      if (task.status === 'done') {
        if (isRecovery) {
          toasts.push({ kind: 'ok', title: tr('toastOnlineRecoveryAttached', { name: task.subject }) })
          refresh()
        } else {
          toasts.push({ kind: 'ok', title: isRuntime ? tr('toastRuntimeReady', { v: task.result || task.subject }) : tr('toastInstallerReady', { v: task.subject }) })
        }
      } else if (task.status === 'canceled') toasts.push({ kind: 'ok', title: tr('toastDownloadPaused') })
      else fail(tr(isRuntime ? 'failRuntime' : isRecovery ? 'failAttachInstaller' : 'failDownload'), task.error ?? '')
    }
    setTaskMap((prev) => upsertTask(prev, task))
  }
  const { task: activeTask, running: runningTasks } = currentTask(taskMap)
  const runtimeTask = Object.values(taskMap)
    .filter((x) => x.kind === 'runtime-install')
    .sort((a, b) => b.updated_at - a.updated_at)[0] ?? null

  const installRuntime = (commit: string) => {
    backend.installRuntimeOnline(commit).catch((e) => fail(tr('failRuntime'), e))
  }
  const setChannel = (candidate: boolean) => {
    backend.setRuntimeChannel(candidate ? 'candidate' : 'stable').then(refresh).catch((e) => fail(tr('failGeneric'), e))
  }
  const cancelTask = (id: string) => { backend.cancelTask(id).catch((e) => fail(tr('failGeneric'), e)) }
  const importRuntime = async () => {
    try {
      const file = await backend.pickFile(tr('importRuntime'), '*.tar.zst;*.zip')
      if (!file) return
      await backend.installRuntimeArchive(file)
      await refresh()
    } catch (e) {
      fail(tr('failRuntime'), e)
    }
  }
  const folderDone = async () => {
    const s = await backend.getState().catch(() => null)
    if (s) setState(s)
    setSetupStage(s?.active_runtime ? null : 'runtime')
  }
  const showSetup = !!state && (state.needs_setup || setupStage === 'runtime')

  const openLogs = (tab: LogTab = 'app') => {
    setLogTab(tab)
    setLogsOpen(true)
    setUnseenErrors(0)
  }

  const toggleLogs = () => {
    setLogsOpen((o) => !o)
    setUnseenErrors(0)
  }

  const loadVMLog = async (serial: boolean, name = selectedVM?.name) => {
    if (!name) return
    try {
      const text = await backend.readVMLogs(name, serial)
      if (serial) setSerialLog(text)
      else setQemuLog(text)
    } catch (e) {
      if (serial) setSerialLog(errText(e))
      else setQemuLog(errText(e))
    }
  }

  const loadSerial = (name?: string) => loadVMLog(true, name)
  const loadQemu = (name?: string) => loadVMLog(false, name)

  const fail = (title: string, e: unknown) =>
    toasts.push({ kind: 'error', title, description: errText(e), action: { label: tr('viewLogs'), onClick: () => openLogs('app') } })

  const runVMAction = async (name: string, action: VMAction, fn: () => Promise<void>, okTitle?: string) => {
    setBusy((b) => ({ ...b, [name]: action }))
    try {
      await fn()
      if (okTitle) toasts.push({ kind: 'ok', title: okTitle })
      await refresh()
    } catch (e) {
      fail(tr(failKey[action]), e)
    } finally {
      setBusy((b) => {
        const { [name]: _, ...rest } = b
        return rest
      })
    }
  }

  // Paste as keystrokes: the backend refuses text a US keyboard can't type
  // (ErrNotTypeable in type_flow.go), which gets a message of its own.
  const typeInto = async (name: string, fn: () => Promise<number>) => {
    setBusy((b) => ({ ...b, [name]: 'type' }))
    try {
      const n = await fn()
      toasts.push({ kind: 'ok', title: tr('toastTyped', { n }) })
    } catch (e) {
      if (errText(e).includes('not typeable')) {
        toasts.push({ kind: 'error', title: tr('failType'), description: tr('typeUntypeable') })
      } else {
        fail(tr('failType'), e)
      }
    } finally {
      setBusy((b) => {
        const { [name]: _, ...rest } = b
        return rest
      })
    }
  }

  const attachInstaller = async (name: string, running: boolean) => {
    try {
      const cached = (await backend.listInstallers()) ?? []
      const hasCached = cached.some(
        (x) => !x.partial && (x.kind === 'offline' || x.kind === 'online' || /\.(img|dmg)$/i.test(x.name)),
      )
      let picked = ''
      if (!hasCached) {
        picked = await backend.pickFile(tr('pickRecoveryTitle'), '*.img;*.dmg')
        if (!picked) {
          setOnlineRecoveryTarget(name)
          return
        }
      }
      setBusy((b) => ({ ...b, [name]: 'attachInstaller' }))
      try {
        const fileName = await backend.attachInstaller(name, picked)
        toasts.push({
          kind: 'ok',
          title: tr(running ? 'toastInstallerAttachedNextStart' : 'toastInstallerAttached', { name: fileName }),
        })
        await refresh()
      } finally {
        setBusy((b) => {
          const { [name]: _, ...rest } = b
          return rest
        })
      }
    } catch (e) {
      fail(tr('failAttachInstaller'), e)
    }
  }

  const onVMAction = (action: VMAction) => {
    if (!selectedVM) return
    const name = selectedVM.name
    const isRunning = selectedVM.state === 'running'
    switch (action) {
      case 'start': return runVMAction(name, action, () => backend.startVM(name))
      case 'stop': return runVMAction(name, action, () => backend.stopVM(name, false), tr('toastStopped', { name }))
      case 'forceStop': return runVMAction(name, action, () => backend.stopVM(name, true), tr('toastStopped', { name }))
      case 'restart': return runVMAction(name, action, () => backend.restartVM(name))
      case 'eject': return runVMAction(name, action, () => backend.ejectInstaller(name), tr('toastEjected'))
      case 'finishInstall': return runVMAction(name, action, () => backend.finishInstall(name), tr(isRunning ? 'toastExitRecoveryNextStart' : 'toastInstallFinished'))
      case 'enterRecovery': return runVMAction(name, action, () => backend.enterRecovery(name), tr(isRunning ? 'toastEnterRecoveryNextStart' : 'toastEnterRecovery'))
      case 'attachInstaller': return attachInstaller(name, isRunning)
      case 'attachGuestTools': return runVMAction(name, action, () => backend.attachGuestTools(name), tr(isRunning ? 'toastGuestToolsAttachedNextStart' : 'toastGuestToolsAttached'))
      case 'detachGuestTools': return runVMAction(name, action, () => backend.detachGuestTools(name), tr(isRunning ? 'toastGuestToolsDetachedNextStart' : 'toastGuestToolsDetached'))
      case 'openSharedFolder':
        return backend.openSharedFolder(name).catch((e) => fail(tr('failOpenFolder'), e))
      case 'upgradeNVMe':
        return runVMAction(name, action, () => backend.upgradeDiskToNVMe(name), tr(isRunning ? 'toastNVMeNextStart' : 'toastNVMeReady'))
      case 'exportDiagnostics':
        return runVMAction(name, action, async () => { await backend.exportDiagnostics(name) }, tr('toastDiagExported'))
      case 'cloneVM':
        return setCloneSource(name)
      case 'type': return typeInto(name, () => backend.typeClipboard(name))
      case 'openFolder':
        return backend.openVMFolder(name).catch((e) => fail(tr('failOpenFolder'), e))
      case 'delete': return setDeleteTarget(name)
    }
  }

  const confirmDelete = (keepFiles: boolean) => {
    const name = deleteTarget
    setDeleteTarget(null)
    if (name) runVMAction(name, 'delete', () => backend.deleteVM(name, keepFiles), tr('toastDeleted', { name }))
  }

  const confirmOnlineRecovery = () => {
    const name = onlineRecoveryTarget
    setOnlineRecoveryTarget(null)
    if (!name) return
    backend.downloadAndAttachOnlineRecovery(name, 'latest')
      .then(() => toasts.push({ kind: 'ok', title: tr('toastOnlineRecoveryStarted') }))
      .catch((e) => fail(tr('failAttachInstaller'), e))
  }

  const confirmClone = (cloneName: string) => {
    const src = cloneSource
    setCloneSource(null)
    if (!src) return
    runVMAction(src, 'cloneVM', async () => {
      await backend.cloneVMCoW(src, cloneName)
      setSelected(cloneName)
    }, tr('toastCloned', { name: cloneName }))
  }

  const openWizard = () => {
    if (!state?.active_runtime) {
      setSelected(HOST_ID)
      toasts.push({ kind: 'error', title: tr('noRuntimeAlert') })
      return
    }
    setWizardDraft(null)
    setShowWizard(true)
  }

  const openWizardWithInstaller = (item: CachedInstaller) => {
    if (!state?.active_runtime) {
      setSelected(HOST_ID)
      toasts.push({ kind: 'error', title: tr('noRuntimeAlert') })
      return
    }
    const existing = new Set((state.vms ?? []).map((v) => v.name.toLowerCase()))
    let defaultName = 'macos-tahoe'
    for (let i = 2; existing.has(defaultName.toLowerCase()); i++) {
      defaultName = `macos-tahoe-${i}`
    }
    const isOffline = item.kind === 'offline' && !!item.version
    setWizardDraft({
      step: 1,
      opts: {
        name: defaultName,
        dir: '',
        source_mode: isOffline ? 'offline' : 'installer',
        macos: isOffline ? item.version : '',
        offline: isOffline,
        installer: isOffline ? '' : item.path,
        cpus: state.host.logical_cpus >= 12 ? 8 : 4,
        memory: `${recommendedMemoryGB(state.host)}G`,
        disk_size: '128G',
        disk_mode: 'copy',
        disk_controller: 'nvme',
        graphics: 'reims-vgpu',
        gpu: state.host.recommended_gpu?.vulkan_icd ?? 'auto',
        resolution: recommendedResolution(state.host),
        displays: 1,
        borderless: false,
        capture: false,
        audio: true,
        network: !isOffline,
        ssh_port: 0,
        logs: true,
        guest_lang: defaultGuestLang(locale),
        start: true,
      },
    })
    setShowWizard(true)
  }

  // The wizard closes as soon as the create starts; progress lives in the status bar
  // (vm-create task). On failure the toast reopens the wizard with the same answers.
  const submitCreate = (payload: CreateOpts, draft: WizardDraft) => {
    setShowWizard(false)
    setWizardDraft(null)
    const name = payload.name
    backend.createVM(payload)
      .then(() => {
        toasts.push({ kind: 'ok', title: tr('toastCreated', { name }) })
        setSelected(name)
        return refresh()
      })
      .catch((e) => {
        void refresh()
        toasts.push({
          kind: 'error',
          title: tr('failCreate', { name }),
          description: errText(e),
          action: { label: tr('backToEdit'), onClick: () => { setWizardDraft(draft); setShowWizard(true) } },
        })
      })
  }

  const copy = async (text: string) => {
    try {
      await navigator.clipboard.writeText(text)
      toasts.push({ kind: 'ok', title: tr('toastCopied') })
    } catch (e) {
      fail(tr('failGeneric'), e)
    }
  }

  const setLang = async (l: Locale) => {
    await backend.setLocale(l)
    refresh()
  }

  // Global shortcuts (docs/ui-redesign.md §7.3). Dialogs own the keyboard while open.
  const shortcutRef = useRef<(e: KeyboardEvent) => void>(() => {})
  shortcutRef.current = (e: KeyboardEvent) => {
    if (!e.ctrlKey || e.altKey || e.metaKey) return
    if (showWizard || showSettings || deleteTarget) return
    const k = e.key.toLowerCase()
    if (k === 'n') { e.preventDefault(); openWizard() }
    else if (k === ',' && detail) { e.preventDefault(); setShowSettings(true) }
    else if (k === 'l') { e.preventDefault(); toggleLogs() }
  }
  useEffect(() => {
    const h = (e: KeyboardEvent) => shortcutRef.current(e)
    window.addEventListener('keydown', h)
    return () => window.removeEventListener('keydown', h)
  }, [])

  return (
    <TooltipProvider>
      <div className="app-shell">
        <header className="titlebar" onDoubleClick={() => backend.winToggleMaximise()}>
          <div className="brand">
            <img className="brand-mark" src="/logo.svg" alt="" aria-hidden="true" />
            Reims-Go
          </div>
          <div className="titlebar-right" onDoubleClick={(e) => e.stopPropagation()}>
            <button
              type="button"
              className="theme-toggle"
              aria-label={theme === 'light' ? 'Dark mode' : 'Light mode'}
              title={theme === 'light' ? '切换深色外观' : '切换浅色外观'}
              onClick={() => setTheme((cur) => (cur === 'light' ? 'dark' : 'light'))}
            >
              {theme === 'light' ? <Moon size={14} /> : <Sun size={14} />}
            </button>
            <div className="win-controls">
              <button type="button" className="win-btn" aria-label={tr('minimize')} onClick={() => backend.winMinimise()}><Minus size={14} /></button>
              <button type="button" className="win-btn" aria-label={tr('maximize')} onClick={() => backend.winToggleMaximise()}><Square size={12} /></button>
              <button type="button" className="win-btn close" aria-label={tr('closeWindow')} onClick={() => backend.requestClose()}><X size={15} /></button>
            </div>
          </div>
        </header>

        {showSetup && state ? (
          <Setup
            locale={locale}
            state={state}
            stage={state.needs_setup ? 'folder' : 'runtime'}
            runtimeTask={runtimeTask}
            onLocale={setLang}
            onFolderDone={folderDone}
            onFinish={() => setSetupStage(null)}
            onError={fail}
            onChannel={setChannel}
            onInstallRuntime={installRuntime}
            onCancelTask={cancelTask}
            onImportRuntime={importRuntime}
          />
        ) : (
        <div className="workspace">
          <Sidebar
            locale={locale}
            vms={vms}
            transitions={state?.transitions ?? {}}
            selected={selected}
            hostReady={hostReady}
            onSelect={setSelected}
            onNew={openWizard}
            downloading={Object.values(taskMap).some((x) => x.kind === 'installer-download' && x.status === 'running')}
          />

          <main className="main">
            <div className="scroll">
              {!state ? (
                <div className="page">
                  {loadError ? <div className="notice notice-error">{loadError}</div> : <span className="muted">…</span>}
                </div>
              ) : selected === INSTALLERS_ID ? (
                <InstallersPage
                  locale={locale}
                  host={state.host}
                  tasks={Object.values(taskMap)}
                  onCreateWithInstaller={openWizardWithInstaller}
                  onError={fail}
                  onToast={(title) => toasts.push({ kind: 'ok', title })}
                />
              ) : selectedVM ? (
                <VMPage
                  locale={locale}
                  name={selectedVM.name}
                  state={effectiveState}
                  detail={detail}
                  stats={vmStats}
                  host={state.host}
                  pending={pending}
                  busyAction={busy[selectedVM.name]}
                  onAction={onVMAction}
                  onSettings={() => setShowSettings(true)}
                  onDelete={() => setDeleteTarget(selectedVM.name)}
                  onViewLogs={() => { openLogs('serial'); loadSerial() }}
                  onCopy={copy}
                  onTypeText={(text) => typeInto(selectedVM.name, () => backend.typeText(selectedVM.name, text))}
                  onToggleBorderless={(enabled) => {
                    backend.toggleBorderless(selectedVM.name, enabled)
                      .then(() => {
                        toasts.push({ kind: 'ok', title: tr(effectiveState === 'running' ? 'toastBorderlessNextStart' : 'toastBorderlessUpdated') })
                        return refresh()
                      })
                      .catch((e) => fail(tr('failGeneric'), e))
                  }}
                  onTogglePreventSleep={(enabled) => {
                    backend.setGuestPreventSleep(selectedVM.name, enabled)
                      .then(() => {
                        toasts.push({ kind: 'ok', title: tr(enabled ? 'toastPreventSleepOn' : 'toastPreventSleepOff') })
                        return refresh()
                      })
                      .catch((e) => fail(tr('failGuestTools'), e))
                  }}
                  onDeliverFile={() => {
                    backend.deliverFileToGuest(selectedVM.name)
                      .then((fileName) => {
                        if (fileName) toasts.push({ kind: 'ok', title: tr('toastFileDelivered', { name: fileName }) })
                      })
                      .catch((e) => fail(tr('failGuestTools'), e))
                  }}
                />
              ) : (
                <HostView
                  state={state}
                  locale={locale}
                  onRefresh={refresh}
                  onError={fail}
                  onSetLocale={setLang}
                  runtimeTask={runtimeTask}
                  onChannel={setChannel}
                  onInstallRuntime={installRuntime}
                  onCancelTask={cancelTask}
                />
              )}
            </div>

            <LogPanel
              locale={locale}
              open={logsOpen}
              onToggle={toggleLogs}
              tab={selectedVM ? logTab : 'app'}
              onTab={(tab) => { setLogTab(tab); if (tab === 'serial') loadSerial(); if (tab === 'qemu') loadQemu() }}
              lines={logLines}
              unseenErrors={unseenErrors}
              onClear={() => setLogLines([])}
              serialText={serialLog}
              qemuText={qemuLog}
              showSerial={!!selectedVM}
              onRefreshSerial={() => loadSerial()}
              onRefreshQemu={() => loadQemu()}
              task={activeTask}
              runningTasks={runningTasks}
              onCancelTask={cancelTask}
            />
          </main>
        </div>
        )}

        {showWizard && state && (
          <CreateWizard
            locale={locale}
            host={state.host}
            draft={wizardDraft}
            onClose={() => { setShowWizard(false); setWizardDraft(null) }}
            onSubmit={submitCreate}
          />
        )}

        {showSettings && state && detail && (
          <SettingsModal
            locale={locale}
            detail={detail}
            stats={vmStats}
            host={state.host}
            optimizations={state.optimizations}
            running={effectiveState === 'running'}
            onCopy={copy}
            onDiskChanged={refresh}
            onClose={() => setShowSettings(false)}
            onSaved={() => {
              setShowSettings(false)
              toasts.push({ kind: 'ok', title: tr(effectiveState === 'running' ? 'toastSavedNextStart' : 'toastSaved') })
              refresh()
            }}
          />
        )}

        {deleteTarget && (
          <DeleteDialog locale={locale} name={deleteTarget} onCancel={() => setDeleteTarget(null)} onConfirm={confirmDelete} />
        )}

        {cloneSource && (
          <CloneDialog
            locale={locale}
            sourceName={cloneSource}
            defaultCloneName={`${cloneSource}-clone`}
            onCancel={() => setCloneSource(null)}
            onConfirm={confirmClone}
          />
        )}

        {onlineRecoveryTarget && (
          <OnlineRecoveryDialog
            locale={locale}
            name={onlineRecoveryTarget}
            onCancel={() => setOnlineRecoveryTarget(null)}
            onConfirm={confirmOnlineRecovery}
          />
        )}

        <Toaster items={toasts.items} onRemove={toasts.remove} closeLabel={tr('close')} />
      </div>
    </TooltipProvider>
  )
}
