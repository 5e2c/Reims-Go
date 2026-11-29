import { AlertTriangle, Download, LoaderCircle, Package, Pause, Plus, RefreshCw, Trash } from 'lucide-react'
import React, { useEffect, useState } from 'react'
import { I18nKey, t } from '../i18n'
import { taskDetail } from '../lib/tasks'
import { CachedInstaller, HostReport, Locale, Release, Task } from '../types'
import { Button, IconButton } from '../ui/controls'
import { api } from '../wails'

interface Props {
  locale: Locale
  host: HostReport
  tasks: Task[]
  onCreateWithInstaller: (item: CachedInstaller) => void
  onError: (title: string, e: unknown) => void
  onToast: (title: string) => void
}

const gb = (b: number) => (b >= 1e9 ? `${(b / 1e9).toFixed(1)} GB` : `${Math.max(1, Math.ceil(b / 1e6))} MB`)

// reims-util creates the whole image as soon as a download starts (19.7 GB for an
// 18.4 GB release, measured 2026-11-28): reserve 10% over the release size.
const needBytes = (r: Release) => r.size * 1.1

/** Offline installers (roadmap M2.2): what is downloaded, and Apple's releases to download. */
export const InstallersPage: React.FC<Props> = ({ locale, host, tasks, onCreateWithInstaller, onError, onToast }) => {
  const tr = (k: I18nKey, v?: Record<string, string | number>) => t(locale, k, v)
  const [cached, setCached] = useState<CachedInstaller[] | null>(null)
  const [releases, setReleases] = useState<Release[] | null>(null)
  const [releasesErr, setReleasesErr] = useState('')
  const [confirmDelete, setConfirmDelete] = useState('')

  const downloads = tasks.filter((x) => x.kind === 'installer-download')
  const running = (version: string) => downloads.find((x) => x.status === 'running' && x.subject === version)
  const finishedCount = downloads.filter((x) => x.status !== 'running').length

  const loadCached = () => api.ListInstallers().then((l) => setCached(l ?? [])).catch((e) => onError(tr('failGeneric'), e))
  const loadReleases = () => {
    setReleases(null)
    setReleasesErr('')
    api.ListOfflineReleases()
      .then((l) => setReleases(l ?? []))
      .catch((e) => setReleasesErr(String(e).replace(/^Error:\s*/, '')))
  }
  useEffect(() => { loadReleases() }, [])
  // Refresh the downloaded list whenever a download starts or ends.
  useEffect(() => { loadCached() }, [finishedCount, downloads.length])

  const isDownloaded = (v: string) => (cached ?? []).some((c) => c.kind === 'offline' && !c.partial && c.version === v)

  const download = (version: string) => {
    api.DownloadInstaller(version).catch((e) => onError(tr('failDownload'), e))
  }

  const remove = async (name: string) => {
    if (confirmDelete !== name) { setConfirmDelete(name); return }
    setConfirmDelete('')
    try {
      await api.DeleteInstaller(name)
      onToast(tr('toastDeleted', { name }))
      loadCached()
    } catch (e) {
      onError(tr('failDelete'), e)
    }
  }

  const progress = (task: Task) => (
    <span className="task-inline row-sub">
      <LoaderCircle size={14} className="spin" aria-hidden="true" />
      {task.percent >= 0 && (
        <span className="progress" aria-hidden="true">
          <span className="progress-fill" style={{ transform: `scaleX(${Math.max(0, Math.min(1, task.percent / 100))})` }} />
        </span>
      )}
      <span>{task.percent >= 0 ? `${Math.floor(task.percent)}%` : ''} {taskDetail(task)}</span>
    </span>
  )

  const skeleton = (rows: number, label?: string) => (
    <div className="skeleton-list" role="status" aria-label={label}>
      {Array.from({ length: rows }).map((_, i) => (
        <div className="skeleton-row" key={i} aria-hidden="true">
          <div className="skeleton-stack">
            <div className="skeleton-bar w-title" />
            <div className="skeleton-bar w-sub" />
          </div>
          <div className="skeleton-bar w-btn" />
        </div>
      ))}
    </div>
  )

  return (
    <div className="page">
      <header className="page-head">
        <div className="page-title"><h1>{tr('installersTitle')}</h1></div>
        <div className="actions">
          <IconButton label={tr('refresh')} icon={<RefreshCw size={16} />} onClick={() => { loadCached(); loadReleases() }} />
        </div>
      </header>

      <section className="section">
        <div className="section-title">{tr('installersDownloaded')}</div>
        {cached === null ? (
          skeleton(2, tr('installersDownloaded'))
        ) : cached.length === 0 ? (
          <div className="empty-panel">
            <Package size={22} aria-hidden="true" />
            <span>{tr('installersEmpty')}</span>
          </div>
        ) : (
        <div className="list">
          {cached.map((c) => {
            const task = c.version ? running(c.version) : undefined
            return (
              <div className="row" key={c.name}>
                <div className="row-main">
                  <div className="row-title">
                    {c.title ?? c.name} {c.version}
                    {c.build && <span className="muted">({c.build})</span>}
                    {c.kind === 'offline' && !c.partial && <span className="badge badge-ok">{tr('installersKindOffline')}</span>}
                    {c.kind === 'online' && !c.partial && <span className="badge">{tr('installersKindOnline')}</span>}
                    {c.partial && !task && <span className="badge badge-warn">{tr('installersPartial')}</span>}
                  </div>
                  {task ? progress(task) : <div className="row-sub mono">{c.name} · {gb(c.bytes)}</div>}
                </div>
                <div className="row-right">
                  {task ? (
                    <IconButton label={tr('pauseDownload')} icon={<Pause size={16} />} onClick={() => api.CancelTask(task.id)} />
                  ) : (
                    <>
                      {!c.partial && (c.kind === 'offline' || c.kind === 'online') && (
                        <Button variant={c.kind === 'offline' ? 'primary' : 'secondary'} icon={<Plus size={14} />} onClick={() => onCreateWithInstaller(c)}>
                          {tr('installersCreateVM')}
                        </Button>
                      )}
                      {c.partial && c.kind === 'offline' && c.version && (
                        <Button icon={<Download size={14} />} onClick={() => download(c.version!)}>{tr('installersResume')}</Button>
                      )}
                      {confirmDelete === c.name ? (
                        <Button variant="danger" onClick={() => remove(c.name)}>{tr('installersDeleteConfirm')}</Button>
                      ) : (
                        <IconButton label={tr('installersDelete')} icon={<Trash size={15} />} onClick={() => remove(c.name)} />
                      )}
                    </>
                  )}
                </div>
              </div>
            )
          })}
        </div>
        )}
      </section>

      <section className="section">
        <div className="section-title">{tr('installersAvailable')}</div>
        {releasesErr ? (
          <div className="notice notice-error" role="alert">
            <span className="notice-main">
              <AlertTriangle size={15} className="notice-icon" aria-hidden="true" />
              <span>{tr('offlineListFailed')}：{releasesErr}</span>
            </span>
          </div>
        ) : releases === null ? (
          <>
            {skeleton(3, tr('offlineLoading'))}
            <span className="hint">{tr('offlineLoading')}</span>
          </>
        ) : (
        <div className="list">
          {releases.map((r) => {
            const task = running(r.version)
            const done = isDownloaded(r.version)
            const short = !done && !task && host.free_disk_gb > 0 && host.free_disk_gb * 1e9 < needBytes(r)
            return (
              <div className="row" key={r.product}>
                <div className="row-main">
                  <div className="row-title">
                    {r.title} {r.version}
                    <span className="muted">({r.build})</span>
                  </div>
                  {task ? progress(task) : (
                    <div className="row-sub">
                      {r.posted} · {gb(r.size)}
                      {short && <span className="warn-text"> · {tr('installersNoSpace', { need: Math.ceil(needBytes(r) / 1e9), free: host.free_disk_gb.toFixed(0) })}</span>}
                    </div>
                  )}
                </div>
                <div className="row-right">
                  {task ? (
                    <IconButton label={tr('pauseDownload')} icon={<Pause size={16} />} onClick={() => api.CancelTask(task.id)} />
                  ) : done ? (
                    <span className="badge badge-ok">{tr('offlineCached')}</span>
                  ) : (
                    <Button icon={<Download size={14} />} disabled={short} onClick={() => download(r.version)}>{tr('installersDownload')}</Button>
                  )}
                </div>
              </div>
            )
          })}
        </div>
        )}
        <span className="hint">{tr('installersHint')}</span>
      </section>
    </div>
  )
}
