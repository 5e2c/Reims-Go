import { Cpu, HardDrive, MemoryStick, RefreshCw, ShieldCheck } from 'lucide-react'
import React, { useState } from 'react'
import { I18nKey, t } from '../i18n'
import { AppState, Locale, Task } from '../types'
import { Button, IconButton } from '../ui/controls'
import { backend } from '../wails'
import { RuntimeOnline } from './RuntimeOnline'

interface Props {
  state: AppState
  locale: Locale
  onRefresh: () => void
  onError: (title: string, e: unknown) => void
  onSetLocale: (l: Locale) => void
  runtimeTask: Task | null
  onChannel: (candidate: boolean) => void
  onInstallRuntime: (commit: string) => void
  onCancelTask: (id: string) => void
}

export const HostView: React.FC<Props> = ({ state, locale, onRefresh, onError, onSetLocale, runtimeTask, onChannel, onInstallRuntime, onCancelTask }) => {
  const [importing, setImporting] = useState(false)
  const [enabling, setEnabling] = useState(false)
  const { host, config, runtimes } = state
  const tr = (k: I18nKey, v?: Record<string, string | number>) => t(locale, k, v)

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
    await guard(() => backend.enableWHPX())()
    setEnabling(false)
  }

  const pickDataRoot = guard(async () => {
    const dir = await backend.pickDirectory(tr('hostDataRoot'))
    if (dir) await backend.setDataRoot(dir)
  })

  const importRuntime = async () => {
    setImporting(true)
    await guard(async () => {
      const file = await backend.pickFile(tr('importRuntime'), '*.tar.zst;*.zip')
      if (file) await backend.installRuntimeArchive(file)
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
          <div className="tile-head"><ShieldCheck size={14} /> {tr('whpxTitle')}</div>
          <div className={`tile-value ${whpx.tone}`}>{whpx.short}</div>
          <div className="tile-sub">{host.os}/{host.arch}</div>
        </div>
        <div className="tile">
          <div className="tile-head"><Cpu size={14} /> {tr('hostCPU')}</div>
          <div className="tile-value">{tr('hostCoresThreads', { c: host.physical_cores, t: host.logical_cpus })}</div>
          <div className="tile-sub">
            {host.has_hybrid_cores ? tr('hostHybrid', { p: host.p_core_count, e: host.e_core_count }) : tr('hostSymmetric')}
          </div>
        </div>
        <div className="tile">
          <div className="tile-head"><MemoryStick size={14} /> {tr('hostRAM')}</div>
          <div className="tile-value">{tr('hostRAMAvail', { n: host.avail_ram_gb.toFixed(1) })}</div>
          <div className="tile-sub">{tr('hostRAMTotal', { n: host.total_ram_gb.toFixed(1) })}</div>
        </div>
        <div className="tile">
          <div className="tile-head"><HardDrive size={14} /> {tr('hostDisk')}</div>
          <div className="tile-value">{host.free_disk_gb.toFixed(0)} GB</div>
          <div className="tile-sub mono">{config.data_root}</div>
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
            channel={config.runtime_channel === 'candidate' ? 'candidate' : 'stable'}
            installed={runtimes ?? []}
            task={runtimeTask}
            onChannel={onChannel}
            onInstall={onInstallRuntime}
            onCancel={onCancelTask}
          />
        </div>
        <div className="list">
          {!runtimes || runtimes.length === 0 ? (
            <div className="row"><span className="row-sub">{tr('noRuntime')}</span></div>
          ) : (
            runtimes.map((rt) => (
              <div className="row" key={rt.commit}>
                <div className="row-main">
                  <div className="row-title">
                    <span className="mono">{rt.commit}</span>
                    <span className="muted">{rt.manifest.qemu_version}</span>
                    {rt.active && <span className="badge badge-ok">{tr('activeBadge')}</span>}
                  </div>
                  <div className="row-sub mono">{rt.dir}</div>
                </div>
                {!rt.active && (
                  <div className="row-right">
                    <Button onClick={guard(() => backend.useRuntime(rt.commit))}>{tr('activate')}</Button>
                  </div>
                )}
              </div>
            ))
          )}
        </div>
      </section>

      <section className="section">
        <div className="section-title">{tr('hostSystem')}</div>
        <div className="list">
          <div className="row">
            <div className="row-main">
              <div className="row-title">{tr('hostWHPX')}</div>
              {whpx.hint && <div className="row-sub">{whpx.hint}</div>}
            </div>
            <div className="row-right">
              {host.whpx === 'missing' ? (
                <Button variant="primary" busy={enabling} onClick={enableWHPX}>{tr('enableWHPX')}</Button>
              ) : (
                <span className={`badge ${whpx.tone === 'ok' ? 'badge-ok' : 'badge-warn'}`}>{whpx.short}</span>
              )}
            </div>
          </div>
          <div className="row">
            <div className="row-main">
              <div className="row-title">{tr('hostDataRoot')}</div>
              <div className="row-sub mono">{config.data_root}</div>
            </div>
            <div className="row-right"><Button onClick={pickDataRoot}>{tr('choose')}</Button></div>
          </div>
          {host.has_hybrid_cores && (
            <div className="row">
              <div className="row-main">
                <div className="row-title">{tr('autoPinPCores')}</div>
                <div className="row-sub mono">{host.p_core_mask_hex}</div>
              </div>
              <div className="row-right">
                <label className="switch">
                  <input
                    type="checkbox"
                    aria-label={tr('autoPinPCores')}
                    checked={config.auto_pin_pcores}
                    onChange={(e) => guard(() => backend.setAutoPinPCores(e.target.checked))()}
                  />
                  <span className="slider" />
                </label>
              </div>
            </div>
          )}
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
                  <div className="row-title">
                    {g.name}
                    <span className={`badge ${g.kind === 'discrete' ? 'badge-accent' : ''}`}>{gpuKind(g.kind)}</span>
                    {host.recommended_gpu?.vulkan_icd === g.vulkan_icd && <span className="badge badge-ok">{tr('gpuRecommended')}</span>}
                  </div>
                  <div className="row-sub mono">{g.vulkan_icd}</div>
                </div>
              </div>
            ))
          )}
        </div>
      </section>

      <section className="section">
        <div className="section-title">{tr('hostPrefs')}</div>
        <div className="list">
          <div className="row">
            <div className="row-main"><div className="row-title">{tr('language')}</div></div>
            <div className="row-right">
              <div className="segmented" role="group" aria-label={tr('language')}>
                <button type="button" aria-pressed={locale === 'zh-CN'} onClick={() => onSetLocale('zh-CN')}>中文</button>
                <button type="button" aria-pressed={locale === 'en-US'} onClick={() => onSetLocale('en-US')}>English</button>
              </div>
            </div>
          </div>
        </div>
      </section>
    </div>
  )
}
