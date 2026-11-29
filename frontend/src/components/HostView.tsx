import { Cpu, HardDrive, MemoryStick, Plus, RefreshCw, ShieldCheck } from 'lucide-react'
import React, { useEffect, useState } from 'react'
import { I18nKey, t } from '../i18n'
import { formatBytes } from '../lib/format'
import { findOptimization, kernelIrqchipHint, optBadgeClass, optStatusLabel } from '../lib/optimizations'
import { AppState, Locale, RuntimeSource, StorageBreakdown, Task } from '../types'
import { Button, IconButton } from '../ui/controls'
import { api } from '../wails'
import { RuntimeOnline } from './RuntimeOnline'

interface Props {
  state: AppState
  locale: Locale
  onRefresh: () => void
  onNewVM?: () => void
  onError: (title: string, e: unknown) => void
  runtimeTask: Task | null
  onChannel: (alpha: boolean) => void
  onSource: (source: RuntimeSource) => void
  onInstallRuntime: (commit: string) => void
  onCancelTask: (id: string) => void
}

export const HostView: React.FC<Props> = ({ state, locale, onRefresh, onNewVM, onError, runtimeTask, onChannel, onSource, onInstallRuntime, onCancelTask }) => {
  const [importing, setImporting] = useState(false)
  const [enabling, setEnabling] = useState(false)
  const [openingSched, setOpeningSched] = useState(false)
  const [storage, setStorage] = useState<StorageBreakdown | null>(null)
  const { host, config, runtimes, optimizations } = state
  const tr = (k: I18nKey, v?: Record<string, string | number>) => t(locale, k, v)

  useEffect(() => {
    let live = true
    api.GetStorageBreakdown().then((s) => { if (live) setStorage(s) }).catch(() => {})
    return () => { live = false }
  }, [state.config.data_root, state.vms?.length, state.runtimes?.length])
  const irqOpt = findOptimization(optimizations, 'kernel_irqchip')
  const rebootOpt = findOptimization(optimizations, 'cold_reboot')
  const gpuOpt = findOptimization(optimizations, 'discrete_gpu')

  const whpx = {
    ready: { short: tr('whpxReady'), hint: '', tone: 'ok' },
    no_hypervisor: { short: tr('whpxNoHvShort'), hint: tr('whpxNoHv'), tone: 'warn' },
    missing: { short: tr('whpxMissingShort'), hint: tr('whpxMissing'), tone: 'warn' },
    unsupported: { short: tr('whpxUnsupportedShort'), hint: tr('whpxUnsupported'), tone: 'warn' },
  }[host.whpx] ?? { short: host.whpx, hint: '', tone: 'warn' }

  const guard = (fn: () => Promise<unknown>) => async () => {
    try {
      await fn()
      onRefresh()
    } catch (e) {
      onError(tr('failGeneric'), e)
    }
  }

  const enableWHPX = async () => {
    setEnabling(true)
    await guard(() => api.EnableWHPX())()
    setEnabling(false)
  }

  // One UAC prompt, then Windows' own Performance Options; the choice shows
  // here on the next refresh.
  const openScheduling = async () => {
    setOpeningSched(true)
    await guard(() => api.OpenProcessorScheduling())()
    setOpeningSched(false)
  }

  const importRuntime = async () => {
    setImporting(true)
    await guard(async () => {
      const file = await api.PickFile(tr('importRuntime'), '*.tar.zst;*.zip')
      if (file) await api.InstallRuntimeArchive(file)
    })()
    setImporting(false)
  }

  const gpuKind = (k: string) =>
    tr(k === 'discrete' ? 'gpuDiscrete' : k === 'integrated' ? 'gpuIntegrated' : k === 'virtual' ? 'gpuVirtual' : 'gpuUnknown')

  const realGPUs = (host.gpus ?? []).filter((g) => g.kind !== 'virtual')

  return (
    <div className="page">
      <header className="page-head">
        <div className="page-title"><h1>{tr('sidebarHost')}</h1></div>
        <div className="actions">
          <IconButton label={tr('refresh')} icon={<RefreshCw size={16} />} onClick={onRefresh} />
        </div>
      </header>

      {(state.vms?.length ?? 0) === 0 && host.whpx === 'ready' && !!state.active_runtime && onNewVM && (
        <section className="welcome-card">
          <h1>{tr('welcomeTitle')}</h1>
          <p>{tr('welcomeSub')}</p>
          <Button variant="primary" icon={<Plus size={14} aria-hidden="true" />} onClick={onNewVM}>
            {tr('newVM')}
          </Button>
        </section>
      )}

      <div className="tiles">
        <div className="tile">
          <div className="tile-head">
            <span className={`tile-icon ${whpx.tone}`} aria-hidden="true"><ShieldCheck size={13} /></span>
            {tr('whpxTitle')}
          </div>
          <div className={`tile-value ${whpx.tone}`}>{whpx.short}</div>
          {host.whpx === 'missing' ? (
            <Button variant="primary" className="tile-action" busy={enabling} onClick={enableWHPX}>{tr('enableWHPX')}</Button>
          ) : whpx.hint ? (
            <div className="tile-sub" title={whpx.hint}>{whpx.hint}</div>
          ) : null}
        </div>
        <div className="tile">
          <div className="tile-head">
            <span className="tile-icon accent" aria-hidden="true"><Cpu size={13} /></span>
            {tr('hostCPU')}
          </div>
          <div className="tile-value">{tr('hostCoresThreads', { c: host.physical_cores, t: host.logical_cpus })}</div>
          {host.p_core_count > 0 && host.e_core_count > 0 && (
            <div className="tile-sub">{host.p_core_count}P + {host.e_core_count}E</div>
          )}
        </div>
        <div className="tile">
          <div className="tile-head">
            <span className="tile-icon accent" aria-hidden="true"><MemoryStick size={13} /></span>
            {tr('hostRAM')}
          </div>
          <div className="tile-value">{tr('hostRAMAvail', { n: host.avail_ram_gb.toFixed(1) })}</div>
          <div className="tile-sub">{tr('hostRAMTotal', { n: host.total_ram_gb.toFixed(1) })}</div>
        </div>
        <div className="tile">
          <div className="tile-head">
            <span className="tile-icon" aria-hidden="true"><HardDrive size={13} /></span>
            {tr('hostDisk')}
          </div>
          <div className="tile-value">{host.free_disk_gb.toFixed(0)} GB</div>
        </div>
      </div>

      {storage && storage.total_bytes > 0 && (() => {
        const tot = Math.max(storage.total_bytes, 1)
        const vmsPct = (storage.vms_bytes / tot) * 100
        const instPct = (storage.installers_bytes / tot) * 100
        const rtPct = (storage.runtimes_bytes / tot) * 100
        return (
          <section className="card">
            <div className="card-title">
              <span>{tr('storageBreakdownTitle')}</span>
              <span className="spacer" />
              <span className="muted tnum" style={{ fontSize: 12, fontWeight: 500 }}>{formatBytes(storage.total_bytes)}</span>
            </div>
            <div className="storage-bar" aria-hidden="true">
              {vmsPct > 0 && <div className="storage-seg-vms" style={{ width: `${vmsPct}%` }} />}
              {instPct > 0 && <div className="storage-seg-inst" style={{ width: `${instPct}%` }} />}
              {rtPct > 0 && <div className="storage-seg-rt" style={{ width: `${rtPct}%` }} />}
            </div>
            <div className="storage-legend">
              <span className="storage-legend-item">
                <span className="storage-dot storage-seg-vms" aria-hidden="true" />
                {tr('storageVMs')} · {formatBytes(storage.vms_bytes)}
              </span>
              <span className="storage-legend-item">
                <span className="storage-dot storage-seg-inst" aria-hidden="true" />
                {tr('storageInstallers')} · {formatBytes(storage.installers_bytes)}
              </span>
              <span className="storage-legend-item">
                <span className="storage-dot storage-seg-rt" aria-hidden="true" />
                {tr('storageRuntimes')} · {formatBytes(storage.runtimes_bytes)}
              </span>
            </div>
          </section>
        )
      })()}

      <section className="section">
        <div className="section-title">
          {tr('hostRuntime')}
          <Button variant="ghost" busy={importing} onClick={importRuntime}>
            {tr('importRuntime')}
          </Button>
        </div>
        <div className="list">
          <RuntimeOnline
            locale={locale}
            channel={config.runtime_channel === 'alpha' ? 'alpha' : 'stable'}
            source={config.runtime_source === 'github' || config.runtime_source === 'gitcode' ? config.runtime_source : 'auto'}
            installed={runtimes ?? []}
            task={runtimeTask}
            onChannel={onChannel}
            onSource={onSource}
            onInstall={onInstallRuntime}
            onCancel={onCancelTask}
          />
          {(runtimes ?? []).filter((rt) => !rt.active).map((rt) => (
            <div className="row" key={rt.commit}>
              <div className="row-main">
                <div className="row-title"><span className="mono">{rt.commit}</span></div>
                <div className="row-sub">{rt.manifest.qemu_version.replace(/^QEMU emulator version\s*/i, 'QEMU ')}</div>
              </div>
              <div className="row-right">
                <Button onClick={guard(() => api.UseRuntime(rt.commit))}>{tr('activate')}</Button>
              </div>
            </div>
          ))}
        </div>
      </section>

      <section className="section">
        <div className="section-title">{tr('hostOptimizations')}</div>
        <div className="list">
          <div className="row">
            <div className="row-main">
              <div className="row-title">
                {tr('optKernelIrqchipTitle')}
                <span className={`badge ${optBadgeClass(irqOpt?.status)}`}>{optStatusLabel(locale, irqOpt?.status)}</span>
              </div>
              <div className="row-sub">{kernelIrqchipHint(locale, irqOpt)}</div>
            </div>
          </div>
          <div className="row">
            <div className="row-main">
              <div className="row-title">
                {tr('optColdRebootTitle')}
                <span className={`badge ${optBadgeClass(rebootOpt?.status)}`}>{optStatusLabel(locale, rebootOpt?.status)}</span>
              </div>
              <div className="row-sub">
                {tr(rebootOpt?.supported ? 'optColdRebootAuto' : 'optColdRebootUnavailable')}
              </div>
            </div>
          </div>
          <div className="row">
            <div className="row-main">
              <div className="row-title">
                {tr('optDiscreteGpuTitle')}
                <span className={`badge ${optBadgeClass(gpuOpt?.status)}`}>{optStatusLabel(locale, gpuOpt?.status)}</span>
              </div>
              <div className="row-sub">
                {gpuOpt?.status === 'recommended'
                  ? tr('optDiscreteGpuRec', { name: gpuOpt.detail ?? '' })
                  : gpuOpt?.status === 'available'
                    ? tr('optDiscreteGpuIntegrated', { name: gpuOpt.detail ?? '' })
                    : tr('optDiscreteGpuUnavailable')}
              </div>
            </div>
          </div>
          <div className="row">
            <div className="row-main">
              <div className="row-title">
                {tr('optSchedTitle')}
                {host.processor_scheduling && (
                  <span className="badge">{tr(host.processor_scheduling === 'background' ? 'optSchedBackground' : 'optSchedPrograms')}</span>
                )}
              </div>
              <div className="row-sub">{tr('optSchedSub')}</div>
            </div>
            <div className="row-right">
              <Button busy={openingSched} onClick={openScheduling}>{tr('optSchedOpen')}</Button>
            </div>
          </div>
        </div>
      </section>

      <section className="section">
        <div className="section-title">{tr('hostGPUs')}</div>
        <div className="list">
          {realGPUs.length === 0 ? (
            <div className="row"><span className="row-sub">—</span></div>
          ) : (
            realGPUs.map((g) => (
              <div className="row" key={g.vulkan_icd}>
                <div className="row-main">
                  <div className="row-title" title={g.vulkan_icd}>
                    {g.name}
                    <span className={`badge ${g.kind === 'discrete' ? 'badge-accent' : ''}`}>{gpuKind(g.kind)}</span>
                    {host.recommended_gpu?.vulkan_icd === g.vulkan_icd && <span className="badge badge-ok">{tr('gpuRecommended')}</span>}
                  </div>
                </div>
              </div>
            ))
          )}
        </div>
      </section>
      {(host.displays?.length ?? 0) > 0 && (
        <section className="section">
          <div className="section-title">{tr('hostDisplays')}</div>
          <div className="list">
            {(host.displays ?? []).map((d, idx) => (
              <div className="row" key={d.name || idx}>
                <div className="row-main">
                  <div className="row-title">
                    {d.width} × {d.height}
                    {d.refresh_hz ? ` @ ${d.refresh_hz}Hz` : ''}
                    <span className="badge">{d.scale_pct || 100}%</span>
                    {d.primary && <span className="badge badge-ok">{tr('hostDisplayPrimary')}</span>}
                  </div>
                </div>
              </div>
            ))}
          </div>
        </section>
      )}
    </div>
  )
}
