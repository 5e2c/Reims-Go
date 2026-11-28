import { Check } from 'lucide-react'
import React, { useEffect, useState } from 'react'
import { I18nKey, t } from '../i18n'
import { shortGPUName } from '../lib/format'
import { CreateOpts, HostReport, Locale, ValidationIssue } from '../types'
import { Button } from '../ui/controls'
import { Modal } from '../ui/dialog'
import { backend } from '../wails'

interface Props {
  locale: Locale
  host: HostReport
  onClose: () => void
  onCreated: (name: string) => void
}

export const CreateWizard: React.FC<Props> = ({ locale, host, onClose, onCreated }) => {
  const tr = (k: I18nKey, v?: Record<string, string | number>) => t(locale, k, v)
  const [step, setStep] = useState(1)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [issues, setIssues] = useState<ValidationIssue[]>([])
  const [cmdPreview, setCmdPreview] = useState('')

  const [opts, setOpts] = useState<CreateOpts>({
    name: 'macos-tahoe',
    dir: '',
    source_mode: 'apple',
    macos: 'tahoe',
    installer: '',
    cpus: host.logical_cpus >= 12 ? 8 : 4,
    memory: host.total_ram_gb >= 24 ? '16G' : '8G',
    disk_size: '128G',
    disk: '',
    disk_mode: 'copy',
    graphics: 'reims-vgpu',
    gpu: host.recommended_gpu?.vulkan_icd ?? 'auto',
    resolution: '1920x1080',
    displays: 1,
    borderless: false,
    audio: true,
    network: true,
    ssh_port: 0,
    logs: true,
    start: true,
  })
  const set = (patch: Partial<CreateOpts>) => setOpts((o) => ({ ...o, ...patch }))

  const buildPayload = (): CreateOpts => {
    const p: CreateOpts = { ...opts }
    if (p.source_mode === 'apple') {
      p.installer = ''
      p.disk = ''
    } else if (p.source_mode === 'installer') {
      p.macos = ''
      p.disk = ''
    } else {
      p.macos = ''
      p.installer = ''
      p.disk_size = ''
    }
    return p
  }

  useEffect(() => {
    if (step !== 5) return
    const payload = buildPayload()
    Promise.all([backend.validateCreate(payload), backend.previewCreate(payload)])
      .then(([iss, cmd]) => {
        setIssues(iss ?? [])
        setCmdPreview(cmd)
      })
      .catch((e) => setErr(String(e)))
  }, [step, opts])

  const pickDir = async () => {
    const dir = await backend.pickDirectory(tr('vmDir'))
    if (dir) set({ dir })
  }

  const pickFile = async (field: 'installer' | 'disk', pattern: string) => {
    const f = await backend.pickFile(tr(field === 'installer' ? 'sourceInstaller' : 'sourceDisk'), pattern)
    if (f) set({ [field]: f })
  }

  const handleCreate = async () => {
    setErr('')
    setBusy(true)
    try {
      const payload = buildPayload()
      await backend.createVM(payload)
      onCreated(payload.name)
    } catch (e) {
      setErr(String(e).replace(/^Error:\s*/, ''))
    } finally {
      setBusy(false)
    }
  }

  const realGPUs = (host.gpus ?? []).filter((g) => g.kind !== 'virtual')
  const steps: I18nKey[] = ['step1', 'step2', 'step3', 'step4', 'step5']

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
    <Modal title={tr('wizardTitle')} closeLabel={tr('close')} dismissable={!busy} onClose={onClose}>
      <nav className="wizard-steps" aria-label={tr('wizardTitle')}>
        {steps.map((key, idx) => {
          const n = idx + 1
          return (
            <button
              key={key}
              type="button"
              className={`wizard-step${step > n ? ' done' : ''}`}
              aria-current={step === n ? 'step' : undefined}
              disabled={busy}
              onClick={() => setStep(n)}
            >
              {step > n && <Check size={12} />}
              {tr(key)}
            </button>
          )
        })}
      </nav>

      <div className="dialog-body">
        {err && <div className="notice notice-error">{err}</div>}

        {step === 1 && (
          <>
            <div className="field">
              <label className="field-label" htmlFor="vm-name">{tr('vmName')}</label>
              <input id="vm-name" className="input" value={opts.name} onChange={(e) => set({ name: e.target.value })} />
            </div>

            <div className="field">
              <label className="field-label" htmlFor="vm-dir">{tr('vmDir')}</label>
              <div className="input-group">
                <input id="vm-dir" className="input mono" value={opts.dir ?? ''} onChange={(e) => set({ dir: e.target.value })} />
                <Button onClick={pickDir}>{tr('choose')}</Button>
              </div>
              <span className="hint">{tr('vmDirHint')}</span>
            </div>

            <fieldset className="field choices fieldset">
              <legend className="field-label">{tr('step1')}</legend>
              {(['apple', 'installer', 'disk'] as const).map((mode) => (
                <label key={mode} className="choice">
                  <input
                    type="radio"
                    name="source"
                    checked={opts.source_mode === mode}
                    onChange={() => set({ source_mode: mode, ...(mode === 'apple' ? { macos: opts.macos || 'tahoe' } : {}) })}
                  />
                  {tr(mode === 'apple' ? 'sourceApple' : mode === 'installer' ? 'sourceInstaller' : 'sourceDisk')}
                </label>
              ))}
            </fieldset>

            {opts.source_mode === 'apple' && (
              <div className="field">
                <label className="field-label" htmlFor="vm-macos">{tr('macosVersion')}</label>
                <select id="vm-macos" className="select" value={opts.macos} onChange={(e) => set({ macos: e.target.value })}>
                  <option value="tahoe">{tr('macosTahoe')}</option>
                </select>
              </div>
            )}

            {opts.source_mode !== 'apple' && (
              <div className="field">
                <label className="field-label" htmlFor="vm-src">
                  {tr(opts.source_mode === 'installer' ? 'sourceInstaller' : 'sourceDisk')}
                </label>
                <div className="input-group">
                  <input
                    id="vm-src"
                    className="input mono"
                    value={(opts.source_mode === 'installer' ? opts.installer : opts.disk) ?? ''}
                    onChange={(e) => set(opts.source_mode === 'installer' ? { installer: e.target.value } : { disk: e.target.value })}
                  />
                  <Button
                    onClick={() => (opts.source_mode === 'installer'
                      ? pickFile('installer', '*.img;*.dmg')
                      : pickFile('disk', '*.qcow2;*.img'))}
                  >
                    {tr('choose')}
                  </Button>
                </div>
              </div>
            )}
          </>
        )}

        {step === 2 && (
          <>
            <div className="field">
              <span className="field-label">{tr('factCPU')} · {tr('hostThreads', { n: host.logical_cpus })}</span>
              {presets(
                [4, 6, 8, 12].filter((n) => n <= Math.max(host.logical_cpus, 4)),
                opts.cpus,
                (n) => tr('cores', { n }),
                (cpus) => set({ cpus }),
              )}
              <span className="hint">{tr('cpuHint')}</span>
            </div>

            <div className="field">
              <label className="field-label" htmlFor="vm-mem">{tr('factMemory')} · {tr('hostMemory', { n: host.total_ram_gb.toFixed(0) })}</label>
              {presets(['4G', '8G', '12G', '16G', '24G'], opts.memory, (m) => m, (memory) => set({ memory }))}
              <input id="vm-mem" className="input" value={opts.memory} onChange={(e) => set({ memory: e.target.value })} />
              <span className="hint">{tr('memHint')}</span>
            </div>
          </>
        )}

        {step === 3 && (
          opts.source_mode !== 'disk' ? (
            <div className="field">
              <label className="field-label" htmlFor="vm-disk">{tr('diskSize')}</label>
              {presets(['64G', '128G', '256G', '512G'], opts.disk_size, (s) => s, (disk_size) => set({ disk_size }))}
              <input id="vm-disk" className="input" value={opts.disk_size ?? ''} onChange={(e) => set({ disk_size: e.target.value })} />
              <span className="hint">{tr('diskSizeHint')}</span>
            </div>
          ) : (
            <div className="field">
              <label className="field-label" htmlFor="vm-diskmode">{tr('diskMode')}</label>
              <select
                id="vm-diskmode"
                className="select"
                value={opts.disk_mode}
                onChange={(e) => set({ disk_mode: e.target.value as 'copy' | 'in-place' })}
              >
                <option value="copy">{tr('diskModeCopy')}</option>
                <option value="in-place">{tr('diskModeInPlace')}</option>
              </select>
            </div>
          )
        )}

        {step === 4 && (
          <>
            <div className="field">
              <label className="field-label" htmlFor="vm-gfx">{tr('graphicsBackend')}</label>
              <select
                id="vm-gfx"
                className="select"
                value={opts.graphics}
                onChange={(e) => set({ graphics: e.target.value as 'reims-vgpu' | 'vmware-svga' })}
              >
                <option value="reims-vgpu">{tr('graphicsReims')}</option>
                <option value="vmware-svga">{tr('graphicsSvga')}</option>
              </select>
            </div>

            {opts.graphics === 'reims-vgpu' && (
              <>
                <div className="field">
                  <label className="field-label" htmlFor="vm-gpu">{tr('gpuSelect')}</label>
                  <select id="vm-gpu" className="select" value={opts.gpu} onChange={(e) => set({ gpu: e.target.value })}>
                    <option value="auto">{tr('gpuAutoOption')}</option>
                    {realGPUs.map((g) => (
                      <option key={g.vulkan_icd} value={g.vulkan_icd}>{shortGPUName(g.name)}</option>
                    ))}
                  </select>
                </div>

                <div className="field-row">
                  <div className="field">
                    <label className="field-label" htmlFor="vm-res">{tr('resolution')}</label>
                    <select id="vm-res" className="select" value={opts.resolution} onChange={(e) => set({ resolution: e.target.value })}>
                      <option value="1920x1080">1920 × 1080</option>
                      <option value="2560x1440">2560 × 1440</option>
                      <option value="2880x1800">2880 × 1800 HiDPI</option>
                      <option value="3840x2160">3840 × 2160 HiDPI</option>
                    </select>
                  </div>
                  <div className="field">
                    <label className="field-label" htmlFor="vm-displays">{tr('displays')}</label>
                    <select id="vm-displays" className="select" value={opts.displays} onChange={(e) => set({ displays: Number(e.target.value) })}>
                      {[1, 2, 3, 4].map((d) => <option key={d} value={d}>{d}</option>)}
                    </select>
                  </div>
                </div>
              </>
            )}

            <div className="field">
              <label className="field-label" htmlFor="vm-ssh">{tr('sshPort')}</label>
              <input
                id="vm-ssh"
                className="input"
                type="number"
                min={0}
                max={65535}
                value={opts.ssh_port ?? 0}
                onChange={(e) => set({ ssh_port: Number(e.target.value) })}
              />
              <span className="hint">{tr('sshPortHint')}</span>
            </div>

            <div className="choices">
              {([
                ['audio', 'enableAudio'],
                ['network', 'enableNetwork'],
                ['logs', 'enableLogs'],
                ['start', 'startAfterCreate'],
              ] as const).map(([key, label]) => (
                <label key={key} className="choice">
                  <input type="checkbox" checked={!!opts[key]} onChange={(e) => set({ [key]: e.target.checked })} />
                  {tr(label)}
                </label>
              ))}
            </div>
          </>
        )}

        {step === 5 && (
          <>
            {issues.length > 0 ? (
              <div className="notice notice-error">
                <ul>{issues.map((i) => <li key={i.field + i.code}>{i.message}</li>)}</ul>
              </div>
            ) : (
              <span className="hint">{tr('validationPassed')}</span>
            )}
            <div className="field">
              <span className="field-label">{tr('commandPreview')}</span>
              <div className="code">{cmdPreview}</div>
            </div>
            {busy && <span className="hint">{tr('creating')}</span>}
          </>
        )}
      </div>

      <div className="dialog-foot">
        <Button variant="ghost" disabled={step === 1 || busy} onClick={() => setStep(step - 1)}>{tr('back')}</Button>
        {step < 5 ? (
          <Button variant="primary" onClick={() => setStep(step + 1)}>{tr('next')}</Button>
        ) : (
          <Button variant="primary" busy={busy} disabled={issues.length > 0} onClick={handleCreate}>{tr('createNow')}</Button>
        )}
      </div>
    </Modal>
  )
}
