import React, { useState } from 'react'
import { I18nKey, t } from '../i18n'
import { recommendedDisplayPresets, recommendedMemoryGB, shortGPUName } from '../lib/format'
import {
  applyKernelIrqchip,
  findOptimization,
  kernelIrqchipHint,
  optBadgeClass,
  optStatusLabel,
  parseKernelIrqchip,
} from '../lib/optimizations'
import { HostReport, Locale, Optimization, SetOpts, ValidationIssue, VMDetail } from '../types'
import { Button } from '../ui/controls'
import { Modal } from '../ui/dialog'
import { backend } from '../wails'

type Cat = 'platform' | 'cpu' | 'memory' | 'storage' | 'network' | 'graphics' | 'audio' | 'input' | 'logs' | 'advanced'

const CATS: { id: Cat; label: I18nKey }[] = [
  { id: 'platform', label: 'catPlatform' },
  { id: 'cpu', label: 'catCPU' },
  { id: 'memory', label: 'catMemory' },
  { id: 'storage', label: 'catStorage' },
  { id: 'network', label: 'catNetwork' },
  { id: 'graphics', label: 'catGraphics' },
  { id: 'audio', label: 'catAudio' },
  { id: 'input', label: 'catInput' },
  { id: 'logs', label: 'catLogs' },
  { id: 'advanced', label: 'catAdvanced' },
]

interface Props {
  locale: Locale
  detail: VMDetail
  host: HostReport
  optimizations?: Optimization[]
  running: boolean
  onClose: () => void
  onSaved: () => void
}

export const SettingsModal: React.FC<Props> = ({ locale, detail, host, optimizations, running, onClose, onSaved }) => {
  const tr = (k: I18nKey, v?: Record<string, string | number>) => t(locale, k, v)
  const irqOpt = findOptimization(optimizations, 'kernel_irqchip')
  const [cat, setCat] = useState<Cat>('cpu')
  const [busy, setBusy] = useState(false)
  const [issues, setIssues] = useState<ValidationIssue[]>([])
  const [err, setErr] = useState('')

  const [form, setForm] = useState<SetOpts>({
    name: detail.name,
    cpus: detail.cpus,
    memory: detail.memory,
    graphics: detail.graphics,
    displays: detail.displays,
    disk_controller: detail.disk_controller,
    resolution: detail.resolution,
    borderless: detail.borderless,
    capture: detail.capture,
    gpu: detail.gpu,
    logs: detail.logs,
    log_level: detail.log_level,
    audio: detail.audio,
    network: detail.network,
    ssh_port: detail.ssh_port,
    stop_timeout: detail.stop_timeout,
    extra_args: detail.extra_args,
  })
  const set = (patch: Partial<SetOpts>) => setForm((f) => ({ ...f, ...patch }))

  const buildDiff = (): SetOpts => {
    const out: SetOpts = { name: detail.name }
    if (form.cpus && form.cpus !== detail.cpus) out.cpus = form.cpus
    if (form.memory && form.memory !== detail.memory) out.memory = form.memory
    if (form.graphics && form.graphics !== detail.graphics) out.graphics = form.graphics
    if (form.displays && form.displays !== detail.displays) out.displays = form.displays
    if (form.disk_controller && form.disk_controller !== detail.disk_controller) out.disk_controller = form.disk_controller
    if (form.resolution && form.resolution !== detail.resolution) out.resolution = form.resolution
    if (form.borderless !== detail.borderless) out.borderless = form.borderless
    if (form.capture !== detail.capture) out.capture = form.capture
    if (form.gpu && form.gpu !== detail.gpu) out.gpu = form.gpu
    if (form.logs !== detail.logs) out.logs = form.logs
    if (form.log_level && form.log_level !== detail.log_level) out.log_level = form.log_level
    if (form.audio !== detail.audio) out.audio = form.audio
    if (form.network !== detail.network) out.network = form.network
    if (form.ssh_port !== detail.ssh_port) out.ssh_port = form.ssh_port
    if (form.stop_timeout !== detail.stop_timeout) out.stop_timeout = form.stop_timeout
    if (form.extra_args !== detail.extra_args) out.extra_args = form.extra_args
    return out
  }

  const handleSave = async () => {
    setErr('')
    setIssues([])
    setBusy(true)
    try {
      const diff = buildDiff()
      const iss = await backend.validateSet(diff)
      if (iss && iss.length > 0) {
        setIssues(iss)
        return
      }
      await backend.applyVMSettings(diff)
      onSaved()
    } catch (e) {
      setErr(String(e).replace(/^Error:\s*/, ''))
    } finally {
      setBusy(false)
    }
  }

  const realGPUs = (host.gpus ?? []).filter((g) => g.kind !== 'virtual')

  const check = (key: 'network' | 'borderless' | 'audio' | 'capture' | 'logs', label: I18nKey) => (
    <label className="choice">
      <input type="checkbox" checked={!!form[key]} onChange={(e) => set({ [key]: e.target.checked })} />
      {tr(label)}
    </label>
  )

  const presets = <T extends string | number>(values: T[], current: T | undefined, label: (v: T) => string, pick: (v: T) => void) => (
    <div className="presets">
      {values.map((v) => (
        <button key={v} type="button" className="preset" aria-pressed={current === v} onClick={() => pick(v)}>
          {label(v)}
        </button>
      ))}
    </div>
  )

  return (
    <Modal
      title={tr('settingsTitle', { name: detail.name })}
      subtitle={tr(running ? 'appliesNextStart' : 'requiresStop')}
      closeLabel={tr('close')}
      dismissable={!busy}
      onClose={onClose}
    >
      <div className="settings-split">
        <nav className="settings-nav" aria-label={tr('settings')}>
          {CATS.map((c) => (
            <button
              key={c.id}
              type="button"
              className="nav-item"
              aria-selected={cat === c.id}
              aria-current={cat === c.id ? 'page' : undefined}
              onClick={() => setCat(c.id)}
            >
              <span className="nav-label">{tr(c.label)}</span>
            </button>
          ))}
        </nav>

        <div className="settings-pane">
          {err && <div className="notice notice-error">{err}</div>}
          {issues.length > 0 && (
            <div className="notice notice-error">
              <ul>{issues.map((i) => <li key={i.field + i.code}>{i.message}</li>)}</ul>
            </div>
          )}

          {cat === 'platform' && (
            <>
              <span className="hint">{tr('platformReadonly')}</span>
              <dl className="kv-list">
                <dt>{tr('fieldKind')}</dt><dd>{detail.kind || '—'}</dd>
                <dt>{tr('fieldCPUModel')}</dt><dd className="mono">{detail.cpu_model || '—'}</dd>
                <dt>{tr('opencore')}</dt><dd>{detail.has_opencore ? tr('configured') : '—'}</dd>
                <dt>{tr('fieldDir')}</dt><dd className="mono">{detail.directory}</dd>
              </dl>
            </>
          )}

          {cat === 'cpu' && (
            <div className="field">
              <label className="field-label" htmlFor="set-cpus">{tr('factCPU')} · {tr('hostThreads', { n: host.logical_cpus })}</label>
              {presets([4, 6, 8, 12].filter((n) => n <= Math.max(host.logical_cpus, 4)), form.cpus, (n) => tr('cores', { n }), (cpus) => set({ cpus }))}
              <input id="set-cpus" className="input" type="number" min={1} max={host.logical_cpus || 64} value={form.cpus ?? 8} onChange={(e) => set({ cpus: Number(e.target.value) })} />
              <span className="hint">{tr('cpuHint')}</span>
            </div>
          )}

          {cat === 'memory' && (
            <div className="field">
              <label className="field-label" htmlFor="set-mem">{tr('factMemory')} · {tr('hostMemory', { n: host.total_ram_gb.toFixed(0) })}</label>
              {presets(['4G', '8G', '12G', '16G', '24G'], form.memory, (m) => m, (memory) => set({ memory }))}
              <input id="set-mem" className="input" value={form.memory ?? ''} onChange={(e) => set({ memory: e.target.value })} />
              <span className="hint">
                {host.commit_avail_gb > 0
                  ? tr('memCommitHint', { avail: host.commit_avail_gb.toFixed(1), rec: recommendedMemoryGB(host) })
                  : tr('memHint')}
              </span>
            </div>
          )}

          {cat === 'storage' && (
            <>
              <div className="field">
                <label className="field-label" htmlFor="set-disk">{tr('fieldDisk')}</label>
                <input id="set-disk" className="input mono" value={detail.disk} readOnly />
              </div>
              <div className="field">
                <label className="field-label" htmlFor="set-ctl">{tr('diskController')}</label>
                <select id="set-ctl" className="select" value={form.disk_controller} onChange={(e) => set({ disk_controller: e.target.value })}>
                  <option value="ahci">SATA</option>
                  <option value="nvme">NVMe</option>
                  <option value="virtio">VirtIO</option>
                </select>
                {detail.has_installer
                  ? <span className="hint warn">{tr('diskControllerWarn')} · {tr('diskControllerInstallHint')}</span>
                  : form.disk_controller === 'ahci' && <span className="hint">{tr('diskControllerNvmeHint')}</span>}
              </div>
            </>
          )}

          {cat === 'network' && (
            <>
              {check('network', 'enableNetwork')}
              <div className="field">
                <label className="field-label" htmlFor="set-ssh">{tr('sshPort')}</label>
                <input id="set-ssh" className="input" type="number" min={0} max={65535} value={form.ssh_port ?? 0} onChange={(e) => set({ ssh_port: Number(e.target.value) })} />
                <span className="hint">{tr('sshPortHint')}</span>
              </div>
            </>
          )}

          {cat === 'graphics' && (
            <>
              <div className="field">
                <label className="field-label" htmlFor="set-gfx">{tr('graphicsBackend')}</label>
                <select id="set-gfx" className="select" value={form.graphics} onChange={(e) => set({ graphics: e.target.value })}>
                  <option value="reims-vgpu">{tr('graphicsReims')}</option>
                  <option value="vmware-svga">{tr('graphicsSvga')}</option>
                </select>
              </div>
              <div className="field">
                <label className="field-label" htmlFor="set-gpu">{tr('gpuSelect')}</label>
                <select id="set-gpu" className="select" value={form.gpu} onChange={(e) => set({ gpu: e.target.value })}>
                  <option value="auto">{tr('gpuAutoOption')}</option>
                  {realGPUs.map((g) => <option key={g.vulkan_icd} value={g.vulkan_icd}>{shortGPUName(g.name)}</option>)}
                </select>
                {realGPUs.length === 0 && <span className="hint warn">{tr('gpuUnavailableHint')}</span>}
              </div>
              <div className="field">
                <label className="field-label" htmlFor="set-res">{tr('resolution')}</label>
                <div className="presets">
                  {recommendedDisplayPresets(host).map((p) => (
                    <button
                      key={p.resolution}
                      type="button"
                      className="preset"
                      aria-pressed={form.resolution === p.resolution}
                      onClick={() => set({ resolution: p.resolution })}
                    >
                      {p.label}
                      {p.hidpi && <span className="preset-tag">{tr('hidpiPresetBadge')}</span>}
                      {p.recommended && <span className="preset-tag">· {tr('recommendedBadge')}</span>}
                    </button>
                  ))}
                </div>
                {host.primary_display && (
                  <span className="hint">
                    {tr('hostDisplayHint', {
                      w: host.primary_display.width,
                      h: host.primary_display.height,
                      scale: host.primary_display.scale_pct || 100,
                      rec: host.recommended_resolution || '1920x1080',
                    })}
                  </span>
                )}
              </div>
              <div className="field-row">
                <div className="field">
                  <label className="field-label" htmlFor="set-res">{tr('resolution')}</label>
                  <input id="set-res" className="input" value={form.resolution ?? ''} onChange={(e) => set({ resolution: e.target.value })} />
                </div>
                <div className="field">
                  <label className="field-label" htmlFor="set-displays">{tr('displays')}</label>
                  <input id="set-displays" className="input" type="number" min={1} max={4} value={form.displays ?? 1} onChange={(e) => set({ displays: Number(e.target.value) })} />
                </div>
              </div>
              {(host.displays?.length ?? 0) > 1 && (
                <span className="hint">{tr('multiDisplayHint', { n: host.displays?.length ?? 1 })}</span>
              )}
              {check('borderless', 'fullscreenLaunch')}
              <span className="hint">{tr('fullscreenLaunchHint')}</span>
            </>
          )}

          {cat === 'audio' && check('audio', 'enableAudio')}
          {cat === 'input' && (
            <>
              {check('capture', 'captureInput')}
              <span className="hint">{tr('captureInputHint')}</span>
              <span className="hint">{tr('macKeymapHint')}</span>
            </>
          )}

          {cat === 'logs' && (
            <>
              {check('logs', 'enableLogs')}
              <div className="field">
                <label className="field-label" htmlFor="set-loglevel">{tr('logLevel')}</label>
                <input id="set-loglevel" className="input mono" value={form.log_level ?? ''} onChange={(e) => set({ log_level: e.target.value })} placeholder="info" />
              </div>
            </>
          )}

          {cat === 'advanced' && (
            <>
              <div className="field">
                <label className="field-label">
                  {tr('kernelIrqchipLabel')}
                  {' '}
                  <span className={`badge ${optBadgeClass(irqOpt?.status)}`}>{optStatusLabel(locale, irqOpt?.status)}</span>
                </label>
                <div className="segmented" role="group" aria-label={tr('kernelIrqchipLabel')}>
                  <button
                    type="button"
                    aria-pressed={parseKernelIrqchip(form.extra_args) === 'auto'}
                    onClick={() => set({ extra_args: applyKernelIrqchip(form.extra_args, 'auto') })}
                  >
                    {tr('kernelIrqchipAuto')}
                  </button>
                  <button
                    type="button"
                    disabled={!irqOpt?.supported}
                    aria-pressed={parseKernelIrqchip(form.extra_args) === 'on'}
                    onClick={() => set({ extra_args: applyKernelIrqchip(form.extra_args, 'on') })}
                  >
                    {tr('kernelIrqchipOn')}
                  </button>
                  <button
                    type="button"
                    aria-pressed={parseKernelIrqchip(form.extra_args) === 'off'}
                    onClick={() => set({ extra_args: applyKernelIrqchip(form.extra_args, 'off') })}
                  >
                    {tr('kernelIrqchipOff')}
                  </button>
                </div>
                <span className={`hint ${irqOpt?.status === 'unavailable' && irqOpt.detail?.startsWith('0x') ? 'warn' : ''}`}>
                  {kernelIrqchipHint(locale, irqOpt)}
                </span>
              </div>
              <div className="field">
                <label className="field-label" htmlFor="set-timeout">{tr('stopTimeout')}</label>
                <input id="set-timeout" className="input" type="number" min={0} value={form.stop_timeout ?? 90} onChange={(e) => set({ stop_timeout: Number(e.target.value) })} />
                <span className="hint">{tr('stopTimeoutHint')}</span>
              </div>
              <div className="field">
                <label className="field-label" htmlFor="set-extra">{tr('extraArgs')}</label>
                <input id="set-extra" className="input mono" value={form.extra_args ?? ''} onChange={(e) => set({ extra_args: e.target.value })} />
              </div>
            </>
          )}
        </div>
      </div>

      <div className="dialog-foot">
        <span className="spacer" />
        <Button variant="ghost" disabled={busy} onClick={onClose}>{tr('cancel')}</Button>
        <Button variant="primary" busy={busy} onClick={handleSave}>{tr('save')}</Button>
      </div>
    </Modal>
  )
}
