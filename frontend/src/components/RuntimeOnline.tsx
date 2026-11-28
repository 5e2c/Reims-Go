import { Download, LoaderCircle, Pause } from 'lucide-react'
import React, { useEffect, useState } from 'react'
import { I18nKey, t } from '../i18n'
import { taskDetail } from '../lib/tasks'
import { InstalledRuntime, Locale, RemoteRuntime, Task } from '../types'
import { Button, IconButton } from '../ui/controls'
import { backend } from '../wails'

interface Props {
  locale: Locale
  channel: 'stable' | 'candidate'
  installed: InstalledRuntime[]
  task: Task | null
  onChannel: (candidate: boolean) => void
  onInstall: (commit: string) => void
  onCancel: (taskId: string) => void
}

const gb = (b: number) => (b >= 1e9 ? `${(b / 1e9).toFixed(1)} GB` : `${Math.ceil(b / 1e6)} MB`)

/** "QEMU emulator version 11.1.90" → "QEMU 11.1.90". */
const shortQemu = (v: string) => v.replace(/^QEMU emulator version\s*/i, 'QEMU ')

/**
 * The runtime rows: the active runtime and whether it is current (or, with
 * none installed, the newest release to install), then the candidate switch.
 */
export const RuntimeOnline: React.FC<Props> = ({ locale, channel, installed, task, onChannel, onInstall, onCancel }) => {
  const tr = (k: I18nKey, v?: Record<string, string | number>) => t(locale, k, v)
  const [remote, setRemote] = useState<RemoteRuntime[] | null>(null)
  const [error, setError] = useState('')

  useEffect(() => {
    let live = true
    setRemote(null)
    setError('')
    backend.listRemoteRuntimes()
      .then((list) => { if (live) setRemote(list ?? []) })
      .catch((e) => { if (live) setError(String(e).replace(/^Error:\s*/, '')) })
    return () => { live = false }
  }, [channel, task?.status === 'done'])

  const active = installed.find((i) => i.active) ?? installed[0]
  const latest = remote?.[0]
  const isInstalled = (c: string) => installed.some((i) => i.commit.startsWith(c) || c.startsWith(i.commit))
  const running = task?.status === 'running'
  const updatable = !!latest && !isInstalled(latest.commit)

  let sub: React.ReactNode
  if (running && task) {
    sub = (
      <div className="row-sub task-inline">
        <LoaderCircle size={14} className="spin" />
        {task.percent >= 0 && <span className="progress"><div style={{ width: `${task.percent}%` }} /></span>}
        <span>{task.percent >= 0 ? `${Math.floor(task.percent)}%` : ''} {taskDetail(task)}</span>
      </div>
    )
  } else if (active && !updatable) {
    sub = <div className="row-sub">{shortQemu(active.manifest.qemu_version)}</div>
  } else if (error) {
    sub = <div className="row-sub" title={error}>{tr('runtimeLookupFailed')}</div>
  } else if (!remote) {
    sub = <div className="row-sub">…</div>
  } else if (!latest) {
    sub = <div className="row-sub">{tr('runtimeNoneOnChannel')}</div>
  } else {
    sub = (
      <div className="row-sub">
        {active ? tr('runtimeNewer', { v: latest.commit }) : tr('runtimeLatest', { v: latest.commit })}
        {' · '}{tr(`runtimeChannel_${latest.channel}` as I18nKey)} · {gb(latest.archive_size)}
      </div>
    )
  }

  return (
    <>
      <div className="row">
        <div className="row-main">
          <div className="row-title">
            {active ? <>{tr('runtimeCurrent')} <span className="mono">{active.commit}</span></> : tr('runtimeOnline')}
          </div>
          {sub}
        </div>
        <div className="row-right">
          {running && task?.cancelable ? (
            <IconButton label={tr('pauseDownload')} icon={<Pause size={16} />} onClick={() => onCancel(task.id)} />
          ) : !running && updatable ? (
            <Button variant="primary" icon={<Download size={14} />} onClick={() => onInstall(latest!.commit)}>
              {tr(active ? 'runtimeUpdate' : 'runtimeInstall')}
            </Button>
          ) : !running && active && remote ? (
            <span className="badge badge-ok">{tr('runtimeUpToDate')}</span>
          ) : null}
        </div>
      </div>
      <div className="row">
        <div className="row-main">
          <div className="row-title">{tr('runtimeCandidate')}</div>
          <div className="row-sub">{tr('runtimeCandidateHint')}</div>
        </div>
        <div className="row-right">
          <label className="switch">
            <input
              type="checkbox"
              aria-label={tr('runtimeCandidate')}
              checked={channel === 'candidate'}
              onChange={(e) => onChannel(e.target.checked)}
            />
            <span className="slider" />
          </label>
        </div>
      </div>
    </>
  )
}
