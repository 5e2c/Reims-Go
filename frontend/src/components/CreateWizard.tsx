import { ChevronRight, CircleAlert, CircleCheck, Check, Copy } from 'lucide-react'
import React, { useEffect, useState } from 'react'
import { I18nKey, t } from '../i18n'
import { formatMemory, gpuLabel, recommendedCPUs, recommendedDisplayPresets, recommendedMemoryGB, recommendedResolution, shortGPUName } from '../lib/format'
import { CachedInstaller, CreateOpts, HostReport, Locale, Release, ValidationIssue } from '../types'
import { Button, IconButton } from '../ui/controls'
import { Modal } from '../ui/dialog'
import { backend } from '../wails'

/** Reopen the wizard where the user left it (e.g. after a failed create). */
export interface WizardDraft {
  opts: CreateOpts
  step: number
}

interface Props {
  locale: Locale
  host: HostReport
  draft?: WizardDraft | null
  onClose: () => void
  /** Called with the cleaned payload; the caller runs the create in the background. */
  onSubmit: (payload: CreateOpts, draft: WizardDraft) => void
}

const REVIEW_STEP = 5

// Which wizard step owns each ValidationIssue.field (internal/driver/reims/reims.go ValidateCreate).
const STEP_OF_FIELD: Record<string, number> = {
  name: 1, installer: 1, disk: 1, macos: 1,
  cpus: 2, memory: 2,
  disk_size: 3, disk_controller: 3,
  graphics: 4, gpu: 4, resolution: 4, displays: 4, ssh_port: 4,
}
const stepOfIssue = (i: ValidationIssue) => STEP_OF_FIELD[i.field] ?? REVIEW_STEP

export const CreateWizard: React.FC<Props> = ({ locale, host, draft, onClose, onSubmit }) => {
  const tr = (k: I18nKey, v?: Record<string, string | number>) => t(locale, k, v)
  const [step, setStep] = useState(draft?.step ?? 1)
  // Once the user has reached the review step, keep validating so step markers stay current.
  const [reviewed, setReviewed] = useState(draft?.step === REVIEW_STEP)
  const [checking, setChecking] = useState(false)
  const [err, setErr] = useState('')
  const [issues, setIssues] = useState<ValidationIssue[]>([])
  const [cmdPreview, setCmdPreview] = useState('')

  const [opts, setOpts] = useState<CreateOpts>(draft?.opts ?? {
    name: 'macos-tahoe',
    dir: '',
    // Offline by default: one exact release that installs with no network
    // (roadmap M2.3; `reims-ctl create --help`, upstream 3731afd).
    source_mode: 'offline',
    macos: '',
    offline: true,
    installer: '',
    cpus: recommendedCPUs(host),
    memory: `${recommendedMemoryGB(host)}G`,
    disk_size: '128G',
    disk: '',
    disk_mode: 'copy',
    disk_controller: 'nvme',
    graphics: 'reims-vgpu',
    gpu: host.recommended_gpu?.vulkan_icd ?? 'auto',
    resolution: recommendedResolution(host),
    displays: 1,
    borderless: false,
    capture: false,
    audio: true,
    network: false,
    ssh_port: 0,
    logs: true,
    start: true,
  })
  const set = (patch: Partial<CreateOpts>) => setOpts((o) => ({ ...o, ...patch }))

  const buildPayload = (): CreateOpts => {
    const p: CreateOpts = { ...opts, offline: opts.source_mode === 'offline' }
    if (p.source_mode === 'offline') {
      p.installer = ''
      p.disk = ''
    } else if (p.source_mode === 'apple') {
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
    if (step === REVIEW_STEP) setReviewed(true)
  }, [step])

  // Offline releases come from Apple's catalog (a few seconds); downloaded ones are marked.
  const [releases, setReleases] = useState<Release[] | null>(null)
  const [cached, setCached] = useState<CachedInstaller[]>([])
  const [releasesErr, setReleasesErr] = useState('')
  useEffect(() => {
    if (opts.source_mode !== 'offline' || releases) return
    let live = true
    backend.listInstallers().then((l) => { if (live) setCached(l ?? []) }).catch(() => {})
    backend.listOfflineReleases()
      .then((list) => {
        if (!live) return
        setReleases(list ?? [])
        if (!opts.macos && list && list.length > 0) set({ macos: list[0].version })
      })
      .catch((e) => { if (live) setReleasesErr(String(e).replace(/^Error:\s*/, '')) })
    return () => { live = false }
  }, [opts.source_mode])
  const isCached = (v: string) => cached.some((c) => c.kind === 'offline' && !c.partial && c.version === v)
  const chosenRelease = releases?.find((r) => r.version === opts.macos)
  // reims-util pre-allocates the whole image as it starts (19.7 GB for an 18.4 GB release, measured).
  const needGB = chosenRelease && !isCached(chosenRelease.version) ? Math.ceil((chosenRelease.size * 1.1) / 1e9) : 0

  useEffect(() => {
    if (!reviewed && step !== REVIEW_STEP) return
    let live = true
    setChecking(true)
    const timer = setTimeout(() => {
      const payload = buildPayload()
      Promise.all([backend.validateCreate(payload), backend.previewCreate(payload)])
        .then(([iss, cmd]) => {
          if (!live) return
          setIssues(iss ?? [])
          setCmdPreview(cmd)
          setErr('')
        })
        .catch((e) => { if (live) setErr(String(e).replace(/^Error:\s*/, '')) })
        .finally(() => { if (live) setChecking(false) })
    }, 200)
    return () => { live = false; clearTimeout(timer) }
  }, [step, reviewed, opts])

  const pickDir = async () => {
    const dir = await backend.pickDirectory(tr('vmDir'))
    if (dir) set({ dir })
  }

  const pickFile = async (field: 'installer' | 'disk', pattern: string) => {
    const f = await backend.pickFile(tr(field === 'installer' ? 'sourceInstaller' : 'sourceDisk'), pattern)
    if (f) set({ [field]: f })
  }

  const handleCreate = () => onSubmit(buildPayload(), { opts, step: REVIEW_STEP })
  const issueSteps = new Set(reviewed ? issues.map(stepOfIssue) : [])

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
    <Modal title={tr('wizardTitle')} closeLabel={tr('close')} onClose={onClose}>
      <nav className="wizard-steps" aria-label={tr('wizardTitle')}>
        {steps.map((key, idx) => {
          const n = idx + 1
          const bad = issueSteps.has(n) && n !== REVIEW_STEP
          const done = !bad && (step > n || (reviewed && n < REVIEW_STEP))
          return (
            <button
              key={key}
              type="button"
              className={`wizard-step${done ? ' done' : ''}${bad ? ' has-issue' : ''}`}
              aria-current={step === n ? 'step' : undefined}
              onClick={() => setStep(n)}
            >
              {bad ? <CircleAlert size={12} /> : done && <Check size={12} />}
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
              {(['offline', 'apple', 'installer', 'disk'] as const).map((mode) => (
                <label key={mode} className="choice">
                  <input
                    type="radio"
                    name="source"
                    checked={opts.source_mode === mode}
                    onChange={() => set({
                      source_mode: mode,
                      network: mode !== 'offline',
                      ...(mode === 'apple' ? { macos: 'tahoe' } : {}),
                      ...(mode === 'offline' ? { macos: releases?.[0]?.version ?? '' } : {}),
                    })}
                  />
                  {tr(mode === 'offline' ? 'sourceOffline' : mode === 'apple' ? 'sourceApple' : mode === 'installer' ? 'sourceInstaller' : 'sourceDisk')}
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

            {opts.source_mode === 'offline' && (
              <div className="field">
                <label className="field-label" htmlFor="vm-release">{tr('macosVersion')}</label>
                {releasesErr ? (
                  <div className="notice notice-error">{tr('offlineListFailed')}：{releasesErr}</div>
                ) : !releases ? (
                  <span className="hint">{tr('offlineLoading')}</span>
                ) : (
                  <select id="vm-release" className="select" value={opts.macos} onChange={(e) => set({ macos: e.target.value })}>
                    {releases.map((r) => (
                      <option key={r.product} value={r.version}>
                        {r.title} {r.version} ({r.build}) · {(r.size / 1e9).toFixed(1)} GB{isCached(r.version) ? ` · ${tr('offlineCached')}` : ''}
                      </option>
                    ))}
                  </select>
                )}
                <span className="hint">{tr('offlineHint')}</span>
                {needGB > 0 && host.free_disk_gb > 0 && host.free_disk_gb < needGB + 10 && (
                  <span className="hint warn">{tr('offlineSpaceWarn', { free: host.free_disk_gb.toFixed(0), need: needGB })}</span>
                )}
              </div>
            )}

            {(opts.source_mode === 'installer' || opts.source_mode === 'disk') && (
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
                      : pickFile('disk', '*.qcow2;*.img;*.vmdk;*.raw'))}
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
              <span className="hint">
                {host.commit_avail_gb > 0
                  ? tr('memCommitHint', { avail: host.commit_avail_gb.toFixed(1), rec: recommendedMemoryGB(host) })
                  : tr('memHint')}
              </span>
            </div>
          </>
        )}

        {step === 3 && (
          <>
            {opts.source_mode !== 'disk' ? (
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
            )}
            <div className="field">
              <label className="field-label" htmlFor="vm-diskctl">{tr('diskController')}</label>
              <select
                id="vm-diskctl"
                className="select"
                value={opts.disk_controller ?? 'nvme'}
                onChange={(e) => set({ disk_controller: e.target.value as 'nvme' | 'ahci' | 'virtio' })}
              >
                <option value="nvme">NVMe ({locale === 'zh-CN' ? '推荐' : 'Recommended'})</option>
                <option value="ahci">SATA (AHCI)</option>
                {opts.source_mode === 'disk' && <option value="virtio">VirtIO</option>}
              </select>
              <span className="hint">{tr('diskControllerNvmeHint')}</span>
            </div>
          </>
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
                      {recommendedDisplayPresets(host).map((p) => (
                        <option key={p.resolution} value={p.resolution}>
                          {p.label}
                          {p.hidpi ? ` ${tr('hidpiPresetBadge')}` : ''}
                          {p.recommended ? ` (${tr('recommendedBadge')})` : ''}
                        </option>
                      ))}
                    </select>
                  </div>
                  <div className="field">
                    <label className="field-label" htmlFor="vm-displays">{tr('displays')}</label>
                    <select id="vm-displays" className="select" value={opts.displays} onChange={(e) => set({ displays: Number(e.target.value) })}>
                      {[1, 2, 3, 4].map((d) => <option key={d} value={d}>{d}</option>)}
                    </select>
                  </div>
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
                ['borderless', 'fullscreenLaunch'],
                ['audio', 'enableAudio'],
                ['network', 'enableNetwork'],
                ['capture', 'captureInput'],
                ['logs', 'enableLogs'],
                ['start', 'startAfterCreate'],
              ] as const).map(([key, label]) => (
                <label key={key} className="choice">
                  <input
                    type="checkbox"
                    checked={!!opts[key]}
                    onChange={(e) => set({ [key]: e.target.checked })}
                  />
                  {tr(label)}
                </label>
              ))}
            </div>
            <span className="hint">{tr('captureInputHint')}</span>
            {opts.source_mode === 'offline' && <span className="hint">{tr('networkOfflineHint')}</span>}
          </>
        )}

        {step === 5 && (
          <Review
            locale={locale}
            host={host}
            opts={opts}
            issues={issues}
            checking={checking}
            command={cmdPreview}
            onEdit={setStep}
          />
        )}
      </div>

      <div className="dialog-foot">
        <Button variant="ghost" disabled={step === 1} onClick={() => setStep(step - 1)}>{tr('back')}</Button>
        {step < REVIEW_STEP ? (
          <Button variant="primary" onClick={() => setStep(step + 1)}>{tr('next')}</Button>
        ) : (
          <Button
            variant="primary"
            disabled={checking || !!err || issues.length > 0 || !cmdPreview}
            title={tr('createStartedHint')}
            onClick={handleCreate}
          >
            {tr('createNow')}
          </Button>
        )}
      </div>
    </Modal>
  )
}

interface ReviewProps {
  locale: Locale
  host: HostReport
  opts: CreateOpts
  issues: ValidationIssue[]
  checking: boolean
  command: string
  onEdit: (step: number) => void
}

type Row = { label: string; value: string; mono?: boolean }

const fileName = (p?: string) => (p ?? '').split(/[\\/]/).pop() || (p ?? '')

/** Step ⑤: what will be created, grouped by the step that set it, with the CLI equivalent folded away. */
const Review: React.FC<ReviewProps> = ({ locale, host, opts, issues, checking, command, onEdit }) => {
  const tr = (k: I18nKey, v?: Record<string, string | number>) => t(locale, k, v)
  const [copied, setCopied] = useState(false)
  const onOff = (b?: boolean) => tr(b ? 'summaryOn' : 'off')

  const source = opts.source_mode === 'offline'
    ? tr('summaryOfflineSource', { v: opts.macos ?? '' })
    : opts.source_mode === 'apple'
    ? tr('summaryAppleSource', { v: opts.macos === 'tahoe' ? 'macOS 26 Tahoe' : (opts.macos ?? '') })
    : opts.source_mode === 'installer'
      ? tr('summaryInstallerSource', { file: fileName(opts.installer) })
      : tr('summaryDiskSource', { file: fileName(opts.disk) })

  const res = (opts.resolution ?? '').replace(/x/i, ' × ')
  const graphicsRows: Row[] = opts.graphics === 'reims-vgpu'
    ? [
        { label: tr('factGraphics'), value: `${gpuLabel(locale, opts.gpu, host)} · reims-vgpu` },
        { label: tr('resolution'), value: (opts.displays ?? 1) > 1 ? `${opts.displays} × (${res})` : res },
      ]
    : [{ label: tr('factGraphics'), value: `${tr('softwareGraphics')} · vmware-svga` }]

  const groups: { step: number; title: I18nKey; rows: Row[] }[] = [
    {
      step: 1,
      title: 'step1',
      rows: [
        { label: tr('vmName'), value: opts.name },
        { label: tr('summarySource'), value: source },
        { label: tr('vmDir'), value: opts.dir || tr('summaryDefaultDir'), mono: !!opts.dir },
      ],
    },
    {
      step: 2,
      title: 'step2',
      rows: [
        { label: tr('factCPU'), value: tr('cores', { n: opts.cpus }) },
        { label: tr('factMemory'), value: formatMemory(opts.memory) },
      ],
    },
    {
      step: 3,
      title: 'step3',
      rows: [
        ...(opts.source_mode !== 'disk'
          ? [{ label: tr('diskSize'), value: tr('summaryDiskGrow', { size: formatMemory(opts.disk_size ?? '') }) }]
          : [{ label: tr('diskMode'), value: tr(opts.disk_mode === 'in-place' ? 'diskModeInPlace' : 'diskModeCopy') }]),
        { label: tr('diskController'), value: (opts.disk_controller ?? 'nvme').toUpperCase() === 'AHCI' ? 'SATA' : (opts.disk_controller ?? 'nvme').toUpperCase() },
      ],
    },
    {
      step: 4,
      title: 'step4',
      rows: [
        ...graphicsRows,
        { label: tr('fieldAudio'), value: onOff(opts.audio) },
        { label: tr('fieldNetwork'), value: onOff(opts.network) },
        { label: tr('captureInput'), value: onOff(opts.capture) },
        { label: tr('summarySSH'), value: opts.ssh_port ? tr('summarySSHPort', { n: opts.ssh_port }) : tr('off') },
        { label: tr('summaryLogs'), value: onOff(opts.logs) },
        { label: tr('summaryStartAfter'), value: onOff(opts.start) },
      ],
    },
  ]

  const general = issues.filter((i) => stepOfIssue(i) === REVIEW_STEP)

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(command)
      setCopied(true)
      setTimeout(() => setCopied(false), 1500)
    } catch { /* clipboard unavailable; the text stays selectable */ }
  }

  return (
    <>
      {checking && issues.length === 0 ? (
        <div className="review-status">{tr('validationChecking')}</div>
      ) : issues.length > 0 ? (
        <div className="review-status bad"><CircleAlert size={14} />{tr('issuesCount', { n: issues.length })}</div>
      ) : (
        <div className="review-status ok"><CircleCheck size={14} />{tr('validationPassed')}</div>
      )}

      {general.length > 0 && (
        <div className="notice notice-error">
          <ul>{general.map((i) => <li key={i.field + i.code}>{i.message}</li>)}</ul>
        </div>
      )}

      <div className="review-groups">
        {groups.map((g) => {
          const own = issues.filter((i) => stepOfIssue(i) === g.step)
          return (
            <section key={g.step} className={`review-group${own.length ? ' has-issue' : ''}`} aria-label={tr(g.title)}>
              <header className="review-head">
                <span className="review-title">{tr(g.title)}</span>
                <button type="button" className="link-btn" onClick={() => onEdit(g.step)}>{tr('summaryEdit')}</button>
              </header>
              <dl className="review-rows">
                {g.rows.map((r) => (
                  <React.Fragment key={r.label}>
                    <dt>{r.label}</dt>
                    <dd className={r.mono ? 'mono' : undefined} title={r.value}>{r.value}</dd>
                  </React.Fragment>
                ))}
              </dl>
              {own.length > 0 && (
                <ul className="review-issues">
                  {own.map((i) => <li key={i.field + i.code}><CircleAlert size={12} />{i.message}</li>)}
                </ul>
              )}
            </section>
          )
        })}
      </div>

      <details className="review-cmd">
        <summary><ChevronRight size={14} />{tr('commandToggle')}</summary>
        <div className="review-cmd-body">
          <span className="hint">{tr('commandToggleHint')}</span>
          <div className="review-cmd-box">
            <div className="code">{command || '…'}</div>
            <IconButton
              small
              label={copied ? tr('toastCopied') : tr('copy')}
              icon={copied ? <Check size={14} /> : <Copy size={14} />}
              disabled={!command}
              onClick={copy}
            />
          </div>
        </div>
      </details>
    </>
  )
}
