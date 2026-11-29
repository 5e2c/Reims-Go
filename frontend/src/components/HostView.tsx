import { Cpu, Download, HardDrive, MemoryStick, RefreshCw, ShieldCheck } from 'lucide-react'
import React, { useEffect, useState } from 'react'
import { I18nKey, t } from '../i18n'
import { findOptimization, kernelIrqchipHint, optBadgeClass, optStatusLabel } from '../lib/optimizations'
import { AppState, AppUpdateInfo, Locale, RuntimeSource, Task } from '../types'
import { Button, IconButton } from '../ui/controls'
import { Segmented, Switch } from '../ui/settings'
import { api } from '../wails'
import { RuntimeOnline } from './RuntimeOnline'

interface Props {
  state: AppState
  locale: Locale
  onRefresh: () => void
  onError: (title: string, e: unknown) => void
  onSetLocale: (l: Locale) => void
  runtimeTask: Task | null
  onChannel: (alpha: boolean) => void
  onSource: (source: RuntimeSource) => void
  onInstallRuntime: (commit: string) => void
  onCancelTask: (id: string) => void
}

export const HostView: React.FC<Props> = ({ state, locale, onRefresh, onError, onSetLocale, runtimeTask, onChannel, onSource, onInstallRuntime, onCancelTask }) => {
  const [importing, setImporting] = useState(false)
  const [enabling, setEnabling] = useState(false)
  const [openingSched, setOpeningSched] = useState(false)
  const [appUpdate, setAppUpdate] = useState<AppUpdateInfo | null>(null)
  const [checkingUpdate, setCheckingUpdate] = useState(false)
  const [updateErr, setUpdateErr] = useState('')
  const { host, config, runtimes, optimizations } = state
  const tr = (k: I18nKey, v?: Record<string, string | number>) => t(locale, k, v)

  const runUpdateCheck = async (force: boolean) => {
    setCheckingUpdate(true)
    setUpdateErr('')
    try {
      const info = await api.CheckAppUpdate(force)
      setAppUpdate(info)
    } catch (e) {
      setUpdateErr(String(e).replace(/^Error:\s*/, ''))
    } finally {
      setCheckingUpdate(false)
    }
  }

  useEffect(() => {
    void runUpdateCheck(false)
  }, [])
  const pcoreOpt = findOptimization(optimizations, 'pcore_pin')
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

  const pickDataRoot = guard(async () => {
    const dir = await api.PickDirectory(tr('hostDataRoot'))
    if (dir) await api.SetDataRoot(dir)
  })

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
        <div className="section-title">{tr('settings')}</div>
        <div className="list">
          <div className="row">
            <div className="row-main">
              <div className="row-title">{tr('hostDataRoot')}</div>
              <div className="row-sub mono">{config.data_root}</div>
            </div>
            <div className="row-right"><Button onClick={pickDataRoot}>{tr('choose')}</Button></div>
          </div>
          <div className="row">
            <div className="row-main">
              <div className="row-title">
                {tr('autoPinPCores')}
                <span className={`badge ${optBadgeClass(pcoreOpt?.status)}`}>
                  {optStatusLabel(locale, pcoreOpt?.status)}
                </span>
              </div>
              <div className="row-sub">
                {pcoreOpt?.supported
                  ? tr('optPCoreSub', { detail: pcoreOpt.detail ?? `${host.p_core_count}P+${host.e_core_count}E` })
                  : tr('optPCoreUnavailable')}
              </div>
            </div>
            <div className="row-right">
              <Switch
                label={tr('autoPinPCores')}
                disabled={!pcoreOpt?.supported}
                checked={!!pcoreOpt?.supported && config.auto_pin_pcores}
                onChange={(checked) => guard(() => api.SetAutoPinPCores(checked))()}
              />
            </div>
          </div>
          <div className="row">
            <div className="row-main">
              <div className="row-title">{tr('minimizeToTray')}</div>
              <div className="row-sub">{tr('minimizeToTraySub')}</div>
            </div>
            <div className="row-right">
              <Switch
                label={tr('minimizeToTray')}
                checked={config.minimize_to_tray !== false}
                onChange={(checked) => guard(() => api.SetMinimizeToTray(checked))()}
              />
            </div>
          </div>
          <div className="row">
            <div className="row-main"><div className="row-title">{tr('language')}</div></div>
            <div className="row-right">
              <Segmented
                label={tr('language')}
                value={locale}
                onChange={onSetLocale}
                options={[
                  { value: 'zh-CN', label: '中文' },
                  { value: 'en-US', label: 'English' },
                ]}
              />
            </div>
          </div>
          <div className="row">
            <div className="row-main">
              <div className="row-title">
                {tr('appVersionTitle')} <span className="mono">{state.app_version ?? appUpdate?.current ?? 'v0.2.2'}</span>
                {appUpdate && !appUpdate.has_update && (
                  <span className="badge badge-ok">{tr('appUpToDate')}</span>
                )}
              </div>
              {appUpdate?.has_update ? (
                <div className="row-sub">{tr('appUpdateAvailable', { v: appUpdate.latest })}</div>
              ) : updateErr ? (
                <div className="row-sub" title={updateErr}>{tr('appUpdateLookupFailed')}</div>
              ) : null}
            </div>
            <div className="row-right">
              {appUpdate?.has_update && (appUpdate.page_url || appUpdate.download_url) ? (
                <Button
                  variant="primary"
                  icon={<Download size={14} />}
                  onClick={() => guard(() => api.OpenURL(appUpdate.page_url || appUpdate.download_url || ''))()}
                >
                  {tr('appDownloadUpdate')}
                </Button>
              ) : (
                <Button busy={checkingUpdate} onClick={() => void runUpdateCheck(true)}>
                  {tr('appCheckUpdate')}
                </Button>
              )}
            </div>
          </div>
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
