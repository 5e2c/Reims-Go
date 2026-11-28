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

/** Online runtime install: newest release on the channel, its install button or progress. */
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

  const latest = remote?.[0]
  const isInstalled = (c: string) => installed.some((i) => i.commit.startsWith(c) || c.startsWith(i.commit))
  const running = task?.status === 'running'

  let body: React.ReactNode
  if (running && task) {
    body = (
      <div className="row-sub task-inline">
        <LoaderCircle size={14} className="spin" />
        {task.percent >= 0 && <span className="progress"><div style={{ width: `${task.percent}%` }} /></span>}
        <span>{task.percent >= 0 ? `${Math.floor(task.percent)}%` : ''} {taskDetail(task)}</span>
      </div>
    )
  } else if (error) {
    body = <div className="row-sub" title={error}>{tr('runtimeLookupFailed')}</div>
  } else if (!remote) {
    body = <div className="row-sub">…</div>
  } else if (!latest) {
    body = <div className="row-sub">{tr('runtimeNoneOnChannel')}</div>
  } else {
    body = (
      <div className="row-sub">
        <span className="mono">{tr('runtimeLatest', { v: latest.commit })}</span>
        {' · '}{tr(`runtimeChannel_${latest.channel}` as I18nKey)}
        {' · '}{gb(latest.archive_size)}
        {' · '}{latest.published_at.slice(0, 10)}
      </div>
    )
  }

  return (
    <>
      <div className="row">
        <div className="row-main">
          <div className="row-title">{tr('runtimeOnline')}</div>
          {body}
        </div>
        <div className="row-right">
          {running && task?.cancelable && (
            <IconButton label={tr('pauseDownload')} icon={<Pause size={16} />} onClick={() => onCancel(task.id)} />
          )}
          {!running && latest && (isInstalled(latest.commit)
            ? <span className="badge badge-ok">{tr('runtimeUpToDate')}</span>
            : <Button variant="primary" icon={<Download size={14} />} onClick={() => onInstall(latest.commit)}>{tr('runtimeInstall')}</Button>)}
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
