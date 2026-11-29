import * as Menu from '@radix-ui/react-dropdown-menu'
import {
  Activity,
  AlertTriangle,
  AppWindow,
  Archive,
  Camera,
  ChevronRight,
  Copy,
  CopyPlus,
  Cpu,
  Disc,
  Ellipsis,
  FolderOpen,
  Globe,
  HardDrive,
  Info,
  Keyboard,
  LifeBuoy,
  MemoryStick,
  Monitor,
  Network,
  Play,
  Power,
  RotateCw,
  Settings,
  Square,
  Terminal,
  Trash,
  Upload,
} from 'lucide-react'
import React, { useEffect, useRef, useState } from 'react'
import { I18nKey, t } from '../i18n'
import {
  controllerLabel, formatBytes, formatDiskUsage, formatMemory, formatUptime, graphicsLabel, guestLangLabel,
  parseMemoryGB, pendingChangeText, splitLangLabel, sshCommand,
} from '../lib/format'
import { HostReport, Locale, PendingChange, VMDetail, VMStats, VMThumbnail } from '../types'
import { api, optionalApi } from '../wails'
import { Button, IconButton, StatusShape, Tip, statusKind } from '../ui/controls'
import { Switch } from '../ui/settings'

export type VMAction =
  | 'start'
  | 'stop'
  | 'forceStop'
  | 'restart'
  | 'showWindow'
  | 'copyScreenshot'
  | 'eject'
  | 'finishInstall'
  | 'enterRecovery'
  | 'attachInstaller'
  | 'attachGuestTools'
  | 'detachGuestTools'
  | 'openSharedFolder'
  | 'upgradeNVMe'
  | 'exportDiagnostics'
  | 'cloneVM'
  | 'type'
  | 'sendText'
  | 'delete'
  | 'openFolder'

// Runs from reims-go's pre-extracted HFS+ helper disk (REIMSHELP), bypassing
// macOS Recovery's `installer -target` fallback to read-only `/` and missing `pkgutil`.
const OFFLINE_INSTALL_CMD = 'sh /Volumes/REIMSHELP/install.sh'
const GUEST_TOOLS_INSTALL_CMD = 'sh /Volumes/REIMSTOOLS/Install-Reims-Tools.command'
export const PRIMARY_SHORTCUT = 'Ctrl+Enter'

/** Whether the running backend can bring a VM's window to the front. */
export const canShowVMWindow = () => !!optionalApi('FocusVMWindow')

interface Props {
  locale: Locale
  name: string
  state: string
  detail: VMDetail | null
  stats: VMStats | null
  host: HostReport
  pending: PendingChange[]
  busyAction?: VMAction
  onAction: (action: VMAction) => void
  onSettings: () => void
  onDelete: () => void
  onViewLogs: () => void
  onCopy: (text: string) => void
  onTypeText: (text: string) => void
  onToggleBorderless: (enabled: boolean) => void
  onTogglePreventSleep: (enabled: boolean) => void
  onDeliverFile: () => void
}

type Tone = '' | ' warn' | ' high'
const meterTone = (pct: number, warn = 75, high = 90): Tone => (pct >= high ? ' high' : pct >= warn ? ' warn' : '')
const clampPct = (v: number) => Math.min(100, Math.max(0, v))

interface Spec {
  key: string
  icon: React.ReactNode
  value: string
  tip: string
  /** Cells in the first row reserve a meter slot so the row keeps its height. */
  meter?: { pct: number; tone: Tone; idle: boolean }
}

export const VMPage: React.FC<Props> = ({
  locale, name, state, detail, stats, host, pending, busyAction, onAction, onSettings, onDelete, onViewLogs, onCopy, onTypeText, onTogglePreventSleep, onDeliverFile,
}) => {
  const tr = (k: I18nKey, v?: Record<string, string | number>) => t(locale, k, v)
  const busy = busyAction !== undefined
  const running = state === 'running'
  const transitioning = state === 'starting' || state === 'stopping'
  const canShow = canShowVMWindow()
  const canScreenshot = !!optionalApi('CopyVMScreenshot')

  // Screen thumbnail (thumbnail_flow.go): a fresh frame every 15 s while the VM
  // runs, otherwise the last frame saved. Skipped while this window is hidden;
  // the backend also skips it while the VM's own window is in front.
  const [thumb, setThumb] = useState<VMThumbnail | null>(null)
  useEffect(() => { setThumb(null) }, [name])
  useEffect(() => {
    let live = true
    const pull = () => {
      if (document.hidden) return
      api.GetVMThumbnail(name).then((t) => { if (live && t.data_url) setThumb(t) }).catch(() => {})
    }
    pull()
    const timer = running ? window.setInterval(pull, 15000) : undefined
    return () => { live = false; if (timer) window.clearInterval(timer) }
  }, [name, running])

  // One primary action per state (docs/ui-redesign.md §3.2): Start while
  // stopped, Show Window while running. Ctrl+Enter triggers it (App.tsx).
  let primary: React.ReactNode = null
  let secondary: React.ReactNode = null
  if (state === 'stopped') {
    primary = (
      <Tip label={tr('start')} shortcut={PRIMARY_SHORTCUT}>
        <Button variant="primary" icon={<Play size={14} aria-hidden="true" />} busy={busyAction === 'start'} disabled={busy} onClick={() => onAction('start')}>
          {tr('start')}
        </Button>
      </Tip>
    )
  } else if (state === 'starting') {
    primary = <Button variant="primary" busy>{tr('state_starting')}</Button>
  } else if (state === 'stopping') {
    primary = <Button busy>{tr('state_stopping')}</Button>
  } else if (running) {
    if (canShow) {
      primary = (
        <Tip label={tr('showWindow')} shortcut={PRIMARY_SHORTCUT}>
          <Button variant="primary" icon={<AppWindow size={14} aria-hidden="true" />} busy={busyAction === 'showWindow'} disabled={busy} onClick={() => onAction('showWindow')}>
            {tr('showWindow')}
          </Button>
        </Tip>
      )
    }
    secondary = (
      <Button icon={<Square size={12} aria-hidden="true" />} busy={busyAction === 'stop'} disabled={busy} onClick={() => onAction('stop')}>{tr('stop')}</Button>
    )
  } else if (state === 'broken') {
    primary = <Button variant="primary" icon={<Terminal size={14} aria-hidden="true" />} onClick={onViewLogs}>{tr('viewLogs')}</Button>
  }

  // "More" menu, grouped by purpose; destructive items last (§4.2).
  const installing = !!detail && (detail.has_installer || detail.recovery_mode)
  const menu = (
    <Menu.Root>
      <Tip label={tr('more')}>
        <Menu.Trigger asChild>
          <button type="button" className="icon-btn" aria-label={tr('more')}>
            <Ellipsis size={15} />
          </button>
        </Menu.Trigger>
      </Tip>
      <Menu.Portal>
        <Menu.Content className="menu" align="end" sideOffset={4} collisionPadding={8}>
          {running && (
            <>
              <Menu.Item className="menu-item" disabled={busy} onSelect={() => onAction('restart')}>
                <RotateCw size={14} /> {tr('restart')}
              </Menu.Item>
              <Menu.Item className="menu-item" disabled={busy} onSelect={() => onAction('sendText')}>
                <Keyboard size={14} /> {tr('sendText')}
              </Menu.Item>
              <Menu.Item className="menu-item" disabled={busy} onSelect={() => onAction('type')}>
                <Keyboard size={14} /> {tr('typeClipboard')}
              </Menu.Item>
              {canScreenshot && (
                <Menu.Item className="menu-item" disabled={busy} onSelect={() => onAction('copyScreenshot')}>
                  <Camera size={14} /> {tr('copyScreenshot')}
                </Menu.Item>
              )}
              <Menu.Separator className="menu-sep" />
            </>
          )}
          {detail && (
            <>
              {installing ? (
                <Menu.Item className="menu-item" disabled={busy || transitioning} onSelect={() => onAction('finishInstall')}>
                  <LifeBuoy size={14} /> {tr('finishInstall')}
                </Menu.Item>
              ) : (
                <>
                  <Menu.Item className="menu-item" disabled={busy || transitioning} onSelect={() => onAction('enterRecovery')}>
                    <LifeBuoy size={14} /> {tr('enterRecovery')}
                  </Menu.Item>
                  <Menu.Item className="menu-item" disabled={running || transitioning || busy} onSelect={() => onAction('cloneVM')}>
                    <CopyPlus size={14} /> {tr('cloneVM')}
                  </Menu.Item>
                </>
              )}
              <Menu.Separator className="menu-sep" />
            </>
          )}
          <Menu.Item className="menu-item" onSelect={() => onAction('openFolder')}>
            <FolderOpen size={14} /> {tr('openFolder')}
          </Menu.Item>
          <Menu.Item className="menu-item" onSelect={onViewLogs}>
            <Terminal size={14} /> {tr('viewLogs')}
          </Menu.Item>
          <Menu.Item className="menu-item" disabled={busy} onSelect={() => onAction('exportDiagnostics')}>
            <Archive size={14} /> {tr('exportDiagnostics')}
          </Menu.Item>
          <Menu.Separator className="menu-sep" />
          {(running || transitioning) && (
            <Menu.Item className="menu-item danger" disabled={busyAction === 'forceStop'} onSelect={() => onAction('forceStop')}>
              <Power size={14} /> {tr('forceStop')}
            </Menu.Item>
          )}
          <Menu.Item className="menu-item danger" disabled={running || transitioning || busy} onSelect={onDelete}>
            <Trash size={14} /> {tr('delete')}
          </Menu.Item>
        </Menu.Content>
      </Menu.Portal>
    </Menu.Root>
  )

  // Summary: each fact once, in the user's words (docs/ui-audit.md H1).
  // Row 1 carries live usage bars; raw upstream values stay in "Technical details".
  const specs: Spec[] = []
  if (detail) {
    const live = running && !!stats
    const cpuPct = live ? clampPct(stats!.cpu_percent || 0) : 0
    const memGB = parseMemoryGB(detail.memory) ?? 0
    const rss = live ? stats!.memory_rss_bytes : 0
    const memPct = memGB > 0 && rss > 0 ? clampPct((rss / (memGB * 1024 ** 3)) * 100) : 0
    const diskKnown = !!stats && stats.disk_virtual_bytes > 0 && stats.disk_actual_bytes > 0
    const diskPct = diskKnown ? clampPct((stats!.disk_actual_bytes / stats!.disk_virtual_bytes) * 100) : 0
    const mem = formatMemory(detail.memory)

    specs.push(
      {
        key: 'cpu', icon: <Cpu size={15} aria-hidden="true" />, value: tr('cores', { n: detail.cpus }),
        tip: live ? tr('specCPULiveTip', { n: detail.cpus, pct: Math.round(cpuPct) }) : tr('specCPUTip', { n: detail.cpus }),
        meter: { pct: cpuPct, tone: meterTone(cpuPct), idle: !live },
      },
      {
        key: 'mem', icon: <MemoryStick size={15} aria-hidden="true" />, value: mem,
        tip: live && rss > 0 ? tr('specMemLiveTip', { mem, used: formatBytes(rss) }) : tr('specMemTip', { mem }),
        meter: { pct: memPct, tone: '', idle: !live },
      },
      {
        key: 'disk', icon: <HardDrive size={15} aria-hidden="true" />,
        value: diskKnown ? formatDiskUsage(stats!.disk_actual_bytes, stats!.disk_virtual_bytes) : controllerLabel(detail.disk_controller),
        tip: diskKnown
          ? tr('specDiskUsage', { ctl: controllerLabel(detail.disk_controller), used: formatBytes(stats!.disk_actual_bytes), max: formatBytes(stats!.disk_virtual_bytes) })
          : `${tr('factDisk')}：${controllerLabel(detail.disk_controller)}`,
        meter: { pct: diskPct, tone: meterTone(diskPct, 85, 95), idle: !diskKnown },
      },
      {
        key: 'gfx', icon: <Monitor size={15} aria-hidden="true" />,
        value: graphicsLabel(locale, detail, host),
        tip: `${tr('factGraphics')}：${graphicsLabel(locale, detail, host)}`,
      },
      {
        key: 'net', icon: <Network size={15} aria-hidden="true" />,
        value: detail.network ? tr('netShared') : tr('netOff'),
        tip: !detail.network ? tr('specNetOffTip') : detail.ssh_port > 0 ? tr('specNetSSHTip', { port: detail.ssh_port }) : tr('specNetTip'),
      },
    )
    if (detail.guest_lang) {
      const lang = splitLangLabel('', guestLangLabel(locale, detail.guest_lang))
      specs.push({
        key: 'lang', icon: <Globe size={15} aria-hidden="true" />, value: lang.label,
        tip: `${tr('guestLang')}：${lang.detail ? `${lang.label}（${lang.detail}）` : lang.label}`,
      })
    }
  }

  const copyTechSummary = () => {
    if (!detail) return
    const rows = [
      `${tr('fieldKind')}: ${detail.kind || '—'}`,
      `${tr('fieldCPUModel')}: ${detail.cpu_model || 'auto'}`,
      `${tr('fieldGraphicsBackend')}: ${detail.graphics}`,
      ...(detail.gpu && detail.gpu !== 'auto' ? [`${tr('fieldICD')}: ${detail.gpu}`] : []),
      `${tr('resolution')}: ${detail.displays} × ${detail.resolution}`,
      `${tr('fieldController')}: ${detail.disk_controller}`,
      `${tr('fieldDisk')}: ${detail.disk}`,
      `${tr('fieldNetwork')}: ${detail.network_summary || tr('off')}`,
      `${tr('fieldAudio')}: ${detail.audio_raw || tr('off')}`,
      ...(detail.guest_lang ? [`${tr('guestLang')}: ${detail.guest_lang}`] : []),
      `${tr('fieldDir')}: ${detail.directory}`,
    ]
    onCopy(rows.join('\n'))
  }

  const pillClass = running ? ' is-running' : state === 'broken' ? ' is-broken' : transitioning ? ' is-busy' : ''

  return (
    <div className="page vm-page">
      <section className="vm-hero" aria-labelledby="vm-name">
        <VMScreen
          thumb={thumb}
          running={running}
          startLabel={tr('start')}
          showLabel={tr('showWindow')}
          onStart={state === 'stopped' && !busy ? () => onAction('start') : undefined}
          onShow={running && canShow && !busy ? () => onAction('showWindow') : undefined}
        />
        <h1 className="vm-hero-name" id="vm-name">{name}</h1>
        <div className={`vm-hero-pill${pillClass}`} role="status">
          <StatusShape kind={statusKind(state)} />
          <span>{tr(`state_${state}` as I18nKey)}</span>
          {running && stats && stats.uptime_seconds > 0 && <span className="vm-hero-uptime">· {formatUptime(stats.uptime_seconds, locale)}</span>}
        </div>
        <div className="vm-hero-actions">
          {primary}
          {secondary}
          <Tip label={tr('settings')} shortcut="Ctrl+,">
            <Button icon={<Settings size={14} aria-hidden="true" />} disabled={!detail} onClick={onSettings}>{tr('settingsEllipsis')}</Button>
          </Tip>
          {menu}
        </div>
      </section>

      {specs.length > 0 && (
        <div className={`vm-spec-card${running ? ' is-live' : ''}`} role="list">
          {specs.map((s) => (
            <Tip key={s.key} label={s.tip}>
              <div className="vm-spec-cell" role="listitem" tabIndex={-1}>
                <span className="vm-spec-icon">{s.icon}</span>
                <span className="vm-spec-val">{s.value}</span>
                {s.meter && (
                  <span className="vm-spec-meter" data-idle={s.meter.idle || undefined} aria-hidden="true">
                    <span className={`meter-fill${s.meter.tone}`} style={{ transform: `scaleX(${s.meter.idle ? 0 : s.meter.pct / 100})` }} />
                  </span>
                )}
              </div>
            </Tip>
          ))}
        </div>
      )}

      {state === 'broken' && (
        <div className="notice notice-error" role="alert">
          <span className="notice-main">
            <AlertTriangle size={15} className="notice-icon" aria-hidden="true" />
            <span>{tr('brokenHint')}</span>
          </span>
        </div>
      )}

      {pending.length > 0 && (
        <div className="notice notice-info">
          <span className="notice-main">
            <Info size={15} className="notice-icon" aria-hidden="true" />
            <span className="notice-text">
              <span className="notice-title">{running ? tr('pendingRestartHint') : tr('pendingTitle')}</span>
              <span className="notice-sub">{pending.map((p) => pendingChangeText(locale, p, host)).join(' · ')}</span>
            </span>
          </span>
          {running && (
            <Button busy={busyAction === 'restart'} disabled={busy} onClick={() => onAction('restart')}>
              {tr('restartToApply')}
            </Button>
          )}
        </div>
      )}

      {(host.data_root_drive_type === 'usb' || host.data_root_drive_type === 'removable' || host.data_root_drive_type === 'network') && (
        <div className="notice">
          <span className="notice-main">
            <AlertTriangle size={15} className="notice-icon" aria-hidden="true" />
            <span>{tr('diagExternalDriveWarn', { dir: host.data_root })}</span>
          </span>
        </div>
      )}

      {(host.memory_load_pct ?? 0) >= 85 && (
        <div className="notice">
          <span className="notice-main">
            <AlertTriangle size={15} className="notice-icon" aria-hidden="true" />
            <span>{tr('diagHighMemWarn', { pct: host.memory_load_pct ?? 0 })}</span>
          </span>
        </div>
      )}

      {detail && !detail.has_installer && detail.disk_controller === 'ahci' && (
        <div className="notice notice-info">
          <span className="notice-main">
            <Info size={15} className="notice-icon" aria-hidden="true" />
            <span>{tr('diagAhciUpgradeHint')}</span>
          </span>
          <Button busy={busyAction === 'upgradeNVMe'} disabled={busy} onClick={() => onAction('upgradeNVMe')}>
            {tr('upgradeToNVMe')}
          </Button>
        </div>
      )}

      {detail && installing && (() => {
        const hasInstaller = detail.has_installer
        const isOffline = hasInstaller && /offline-installer/i.test(detail.installer_path ?? '')
        const badgeKey: I18nKey = !hasInstaller
          ? 'guideKindBuiltIn'
          : isOffline
            ? 'guideKindOffline'
            : 'guideKindOnline'
        const finish = (
          <Button
            variant={running ? 'primary' : 'secondary'}
            busy={busyAction === 'finishInstall'}
            disabled={busy}
            onClick={() => onAction('finishInstall')}
          >
            {tr('finishInstall')}
          </Button>
        )
        const step = (n: number, body: React.ReactNode) => (
          <li className="guide-step"><span className="guide-step-num">{n}</span><span className="guide-step-body">{body}</span></li>
        )
        return (
          <section className="card" aria-labelledby="guide-title">
            <h2 className="card-title" id="guide-title">
              {tr('guideTitle')}{' '}
              <span className={`badge ${isOffline ? 'badge-ok' : ''}`}>{tr(badgeKey)}</span>
            </h2>
            {!hasInstaller ? (
              <>
                <ol className="guide-steps">
                  {step(1, tr('guideBuiltIn1'))}
                  {step(2, tr('guideBuiltIn2'))}
                  {step(3, tr('guideBuiltIn3'))}
                </ol>
                <div className="card-foot">
                  <Button
                    icon={<Disc size={14} aria-hidden="true" />}
                    busy={busyAction === 'attachInstaller'}
                    disabled={busy}
                    onClick={() => onAction('attachInstaller')}
                  >
                    {tr('attachInstaller')}
                  </Button>
                  {finish}
                </div>
              </>
            ) : isOffline ? (
              <>
                <ol className="guide-steps">
                  {step(1, tr('guideOffline1'))}
                  {step(2, (
                    <>
                      {tr('guideOffline2')}
                      <div className="cmd-line guide-cmd">
                        <code>{OFFLINE_INSTALL_CMD}</code>
                        <IconButton small label={tr('copy')} icon={<Copy size={14} />} onClick={() => onCopy(OFFLINE_INSTALL_CMD)} />
                        {running && (
                          <IconButton small label={tr('typeIntoVM')} icon={<Keyboard size={14} />} busy={busyAction === 'type'} disabled={busy} onClick={() => onTypeText(OFFLINE_INSTALL_CMD)} />
                        )}
                      </div>
                    </>
                  ))}
                  {step(3, tr('guideOffline3'))}
                </ol>
                <div className="card-foot">{finish}</div>
              </>
            ) : (
              <>
                <ol className="guide-steps">
                  {step(1, tr('guideStep1'))}
                  {step(2, tr('guideStep2'))}
                  {step(3, tr('guideStep3'))}
                </ol>
                <div className="card-foot">{finish}</div>
              </>
            )}
          </section>
        )
      })()}

      {detail && (() => {
        const tools = !installing
        if (!tools && detail.ssh_port <= 0) return null
        const gtConnected = stats?.guest_tools_connected ?? detail.guest_tools_connected ?? false
        const gtMountMode = stats?.guest_tools_mount_mode || detail.guest_tools_mount_mode || ''
        const gtSleepActive = stats?.guest_tools_sleep_guard ?? detail.guest_tools_sleep_active ?? false
        const needsUpgrade = gtConnected && (detail.guest_tools_agent_version ?? 0) > 0 && (detail.guest_tools_agent_version ?? 0) < 3

        // One status word per state; how files are shared goes in the tooltip.
        let gtTone: 'ok' | 'warn' | 'idle' = 'idle'
        let gtStatus: string
        let gtTip: string
        if (needsUpgrade) {
          gtTone = 'warn'; gtStatus = tr('gtStatusUpgrade'); gtTip = tr('guestToolsUpgradeHint')
        } else if (gtConnected) {
          gtTone = 'ok'; gtStatus = tr('gtStatusConnected')
          gtTip = gtMountMode === 'webdav' ? tr('guestToolsModeWebDAV') : gtMountMode === 'sync' ? tr('guestToolsModeSync') : tr('gtStatusConnected')
        } else if (detail.guest_tools_configured) {
          gtStatus = running ? tr('gtStatusWaiting') : tr('gtStatusEnabled')
          gtTip = tr('gtStatusWaitingTip')
        } else {
          gtStatus = tr('gtStatusNone'); gtTip = tr('gtNotInstalledDesc')
        }
        const showInstallCmd = detail.guest_tools_attached && (!gtConnected || needsUpgrade)

        return (
          <section className="section" aria-labelledby="conn-title">
            <h2 className="section-title" id="conn-title">{tr('connGroup')}</h2>
            <div className="conn-list">
              {detail.ssh_port > 0 && (
                <div className="conn-row">
                  <div className="conn-main">
                    <span className="conn-title">SSH</span>
                  </div>
                  <div className="conn-ctrl">
                    <div className="ssh-pill">
                      <code>{sshCommand(detail.ssh_port)}</code>
                      <IconButton small label={tr('copy')} icon={<Copy size={13} />} onClick={() => onCopy(sshCommand(detail.ssh_port))} />
                    </div>
                  </div>
                </div>
              )}
              {tools && (
                <div className="conn-row">
                  <div className="conn-main">
                    <span className="conn-title">{tr('guestToolsTitle')}</span>
                    <Tip label={gtTip}>
                      <span className={`conn-status is-${gtTone}`} tabIndex={0}>
                        <span className="conn-status-dot" aria-hidden="true" />
                        {gtStatus}
                      </span>
                    </Tip>
                  </div>
                  <div className="conn-ctrl">
                    {detail.guest_tools_attached ? (
                      <Button busy={busyAction === 'detachGuestTools'} disabled={busy} onClick={() => onAction('detachGuestTools')}>
                        {tr('detachGuestTools')}
                      </Button>
                    ) : (!gtConnected || needsUpgrade) && (
                      <Button
                        variant={detail.guest_tools_configured ? 'secondary' : 'primary'}
                        icon={<Disc size={13} aria-hidden="true" />}
                        busy={busyAction === 'attachGuestTools'}
                        disabled={busy}
                        onClick={() => onAction('attachGuestTools')}
                      >
                        {needsUpgrade ? tr('gtUpdate') : tr('gtInstall')}
                      </Button>
                    )}
                  </div>
                </div>
              )}
              {tools && showInstallCmd && (
                <div className="conn-row conn-sub">
                  <div className="conn-main">
                    <span className="conn-meta">{tr('gtInstallSub')}</span>
                  </div>
                  <div className="conn-ctrl conn-ctrl-grow">
                    <div className="ssh-pill">
                      <code title={GUEST_TOOLS_INSTALL_CMD}>{GUEST_TOOLS_INSTALL_CMD}</code>
                      <IconButton small label={tr('copy')} icon={<Copy size={13} />} onClick={() => onCopy(GUEST_TOOLS_INSTALL_CMD)} />
                      {running && (
                        <IconButton small label={tr('typeIntoVM')} icon={<Keyboard size={13} />} busy={busyAction === 'type'} disabled={busy} onClick={() => onTypeText(GUEST_TOOLS_INSTALL_CMD)} />
                      )}
                    </div>
                  </div>
                </div>
              )}
              {tools && (
                <div className="conn-row">
                  <div className="conn-main">
                    <span className="conn-title">{tr('sharedFolder')}</span>
                    <span className="conn-meta mono" title="~/Desktop/ReimsShare">~/Desktop/ReimsShare</span>
                  </div>
                  <div className="conn-ctrl">
                    <Button icon={<Upload size={13} aria-hidden="true" />} disabled={busy} onClick={onDeliverFile}>{tr('deliverFileShort')}</Button>
                    <Button icon={<FolderOpen size={13} aria-hidden="true" />} disabled={busy} onClick={() => onAction('openSharedFolder')}>{tr('openShort')}</Button>
                  </div>
                </div>
              )}
              {tools && (
                <div className="conn-row">
                  <div className="conn-main">
                    <span className="conn-title">{tr('guestToolsPreventSleep')}</span>
                    {gtSleepActive && (
                      <span className="conn-meta ok-text"><Activity size={12} aria-hidden="true" /> {tr('guestToolsSleepActive')}</span>
                    )}
                  </div>
                  <div className="conn-ctrl">
                    <Switch label={tr('guestToolsPreventSleep')} checked={!!detail.guest_tools_prevent_sleep} onChange={onTogglePreventSleep} />
                  </div>
                </div>
              )}
            </div>
          </section>
        )
      })()}

      {detail && (
        <details className="tech">
          <summary><ChevronRight size={14} aria-hidden="true" /> {tr('techInfo')}</summary>
          <div className="tech-body">
            <IconButton small className="tech-copy" label={tr('copyTechInfo')} icon={<Copy size={14} />} onClick={copyTechSummary} />
            <dl className="kv-list">
              <dt>{tr('fieldKind')}</dt><dd>{detail.kind || '—'}</dd>
              <dt>{tr('fieldCPUModel')}</dt><dd className="mono">{detail.cpu_model || 'auto'}</dd>
              <dt>{tr('fieldGraphicsBackend')}</dt><dd>{detail.graphics}</dd>
              {detail.gpu && detail.gpu !== 'auto' && (<><dt>{tr('fieldICD')}</dt><dd className="mono">{detail.gpu}</dd></>)}
              <dt>{tr('resolution')}</dt><dd>{detail.displays} × {detail.resolution}</dd>
              <dt>{tr('fieldController')}</dt><dd>{detail.disk_controller}</dd>
              <dt>{tr('fieldDisk')}</dt><dd className="mono">{detail.disk}</dd>
              <dt>{tr('fieldNetwork')}</dt><dd className="mono">{detail.network_summary || tr('off')}</dd>
              <dt>{tr('fieldAudio')}</dt><dd>{detail.audio_raw || tr('off')}</dd>
              {detail.guest_lang && (<><dt>{tr('guestLang')}</dt><dd className="mono">{detail.guest_lang}</dd></>)}
              <dt>{tr('fieldDir')}</dt><dd className="mono">{detail.directory}</dd>
            </dl>
          </div>
        </details>
      )}

      {/* These keys only work inside the VM window, so they show while it runs. */}
      {detail && running && (detail.graphics === 'vmware-svga' ? (
        <p className="vm-footnote">
          <kbd>Ctrl+Alt+F</kbd> {tr('shortcutBarFullscreen')}
          <span className="sep">·</span>
          <kbd>Ctrl+Alt+G</kbd> {tr('shortcutBarRelease')}
        </p>
      ) : detail.capture ? (
        <p className="vm-footnote">
          <kbd>Ctrl+Alt+Win</kbd> {tr('shortcutBarRelease')}
        </p>
      ) : null)}
    </div>
  )
}

/**
 * The VM's own screen as its picture (as UTM and Parallels do): live while it
 * runs (click to bring its window forward), the last frame dimmed while it is
 * stopped (hover shows a start button), and the iMac drawing until a frame
 * exists. Each new frame fades in over the previous one.
 */
const VMScreen: React.FC<{
  thumb: VMThumbnail | null
  running: boolean
  startLabel: string
  showLabel: string
  onStart?: () => void
  onShow?: () => void
}> = ({ thumb, running, startLabel, showLabel, onStart, onShow }) => {
  const prev = useRef<string>('')
  const shown = thumb?.data_url ?? ''
  const under = prev.current !== shown ? prev.current : ''
  useEffect(() => { prev.current = shown }, [shown])

  // The page's own buttons are the keyboard path; the screen is a pointer shortcut.
  const act = onShow ?? onStart
  const overlay = onShow ? (
    <span className="vm-screen-chip" aria-hidden="true"><AppWindow size={13} /> {showLabel}</span>
  ) : onStart ? (
    <span className="vm-screen-play" aria-hidden="true"><Play size={18} fill="currentColor" /></span>
  ) : null

  return (
    <div
      className={`vm-display-unit${act ? ' is-actionable' : ''}`}
      onClick={act}
      title={onShow ? showLabel : onStart ? startLabel : undefined}
    >
      {shown ? (
        <>
          <div className={`vm-screen${running ? ' is-live' : ' is-idle'}`} style={under ? { backgroundImage: `url(${under})` } : undefined}>
            <img key={thumb?.captured_at} className="vm-screen-img" src={shown} alt="" draggable={false} />
            {running && <span className="vm-screen-live" aria-hidden="true" />}
            {overlay}
          </div>
          <div className="vm-display-stand" aria-hidden="true" />
        </>
      ) : (
        <div className="vm-imac-wrap">
          <IMacIcon running={running} />
          {overlay}
        </div>
      )}
    </div>
  )
}

const IMacIcon: React.FC<{ running: boolean }> = ({ running }) => (
  <svg className="vm-imac-svg" viewBox="0 0 120 96" fill="none" aria-hidden="true">
    <defs>
      <linearGradient id="tahoeScreenOn" x1="14" y1="8" x2="106" y2="62" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stopColor="#63d2ff" />
        <stop offset="52%" stopColor="#1d86f2" />
        <stop offset="100%" stopColor="#0d4db3" />
      </linearGradient>
      <linearGradient id="tahoeScreenOff" x1="14" y1="8" x2="106" y2="62" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stopColor="#2e3139" />
        <stop offset="100%" stopColor="#16181d" />
      </linearGradient>
      <linearGradient id="screenSheen" x1="14" y1="9" x2="66" y2="54" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stopColor="rgba(255,255,255,0.22)" />
        <stop offset="100%" stopColor="rgba(255,255,255,0)" />
      </linearGradient>
      <linearGradient id="imacChin" x1="10" y1="61" x2="110" y2="74" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stopColor="#eff1f5" />
        <stop offset="50%" stopColor="#e2e5eb" />
        <stop offset="100%" stopColor="#d3d7df" />
      </linearGradient>
      <linearGradient id="imacStand" x1="50" y1="73" x2="70" y2="90" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stopColor="#bfc4cd" />
        <stop offset="55%" stopColor="#dde0e7" />
        <stop offset="100%" stopColor="#c7ccd5" />
      </linearGradient>
    </defs>
    <path d="M51 73H69L72 88H48L51 73Z" fill="url(#imacStand)" />
    <rect x="42" y="87" width="36" height="3.5" rx="1.75" fill="#cfd4dc" />
    <rect x="10" y="6" width="100" height="68" rx="6.5" fill="#1b1c21" />
    <rect x="10.5" y="6.5" width="99" height="67" rx="6" stroke="rgba(255,255,255,0.14)" strokeWidth="1" />
    <path d="M10 61H110V68C110 71.3137 107.314 74 104 74H16C12.6863 74 10 71.3137 10 68V61Z" fill="url(#imacChin)" />
    <rect x="13.5" y="9.5" width="93" height="49" rx="2.5" fill={running ? 'url(#tahoeScreenOn)' : 'url(#tahoeScreenOff)'} />
    {running && (
      <>
        <path d="M13.5 46C34 37 56 49 79 39.5C92 34 100 36 106.5 38.5V58.5H13.5V46Z" fill="rgba(255,255,255,0.20)" />
        <path d="M13.5 51.5C38 45 64 53 106.5 46.5V58.5H13.5V51.5Z" fill="rgba(255,255,255,0.12)" />
      </>
    )}
    <path d="M13.5 9.5H68L42 58.5H13.5V9.5Z" fill="url(#screenSheen)" />
    <circle cx="60" cy="67.5" r="1.7" fill="#8b9099" />
  </svg>
)
