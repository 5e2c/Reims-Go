import * as Menu from '@radix-ui/react-dropdown-menu'
import {
  Activity,
  AlertTriangle,
  Archive,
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
import { controllerLabel, formatBytes, formatDiskUsage, formatMemory, formatUptime, graphicsLabel, guestLangLabel, splitLangLabel, sshCommand } from '../lib/format'
import { HostReport, Locale, PendingChange, VMDetail, VMStats, VMThumbnail } from '../types'
import { api } from '../wails'
import { Button, IconButton, StatusShape, Tip, statusKind } from '../ui/controls'
import { Switch } from '../ui/settings'

export type VMAction =
  | 'start'
  | 'stop'
  | 'forceStop'
  | 'restart'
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

export const VMPage: React.FC<Props> = ({
  locale, name, state, detail, stats, host, pending, busyAction, onAction, onSettings, onDelete, onViewLogs, onCopy, onTypeText, onTogglePreventSleep, onDeliverFile,
}) => {
  const tr = (k: I18nKey, v?: Record<string, string | number>) => t(locale, k, v)
  const busy = busyAction !== undefined
  const running = state === 'running'
  const transitioning = state === 'starting' || state === 'stopping'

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

  // One primary action per state (docs/ui-redesign.md §3.2). Running has none
  // until "Show VM window" (B5) exists.
  let primary: React.ReactNode = null
  if (state === 'stopped') {
    primary = (
      <Button variant="primary" icon={<Play size={14} />} busy={busyAction === 'start'} disabled={busy} onClick={() => onAction('start')}>
        {tr('start')}
      </Button>
    )
  } else if (state === 'starting') {
    primary = <Button variant="primary" busy>{tr('starting')}</Button>
  } else if (state === 'broken') {
    primary = <Button variant="primary" icon={<Terminal size={14} />} onClick={onViewLogs}>{tr('viewLogs')}</Button>
  }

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
            <Menu.Item className="menu-item" disabled={busy} onSelect={() => onAction('restart')}>
              <RotateCw size={14} /> {tr('restart')}
            </Menu.Item>
          )}
          {running && (
            <Menu.Item className="menu-item" disabled={busy} onSelect={() => onAction('sendText')}>
              <Keyboard size={14} /> {tr('sendText')}
            </Menu.Item>
          )}
          {running && (
            <Menu.Item className="menu-item" disabled={busy} onSelect={() => onAction('type')}>
              <Keyboard size={14} /> {tr('typeClipboard')}
            </Menu.Item>
          )}
          {(running || transitioning) && (
            <Menu.Item className="menu-item danger" disabled={busyAction === 'forceStop'} onSelect={() => onAction('forceStop')}>
              <Power size={14} /> {tr('forceStop')}
            </Menu.Item>
          )}
          {detail && !detail.has_installer && !detail.recovery_mode && (
            <Menu.Item className="menu-item" disabled={busy || transitioning} onSelect={() => onAction('enterRecovery')}>
              <LifeBuoy size={14} /> {tr('enterRecovery')}
            </Menu.Item>
          )}
          {detail && (detail.has_installer || detail.recovery_mode) && (
            <Menu.Item className="menu-item" disabled={busy || transitioning} onSelect={() => onAction('finishInstall')}>
              <LifeBuoy size={14} /> {tr('finishInstall')}
            </Menu.Item>
          )}
          {detail && !detail.has_installer && !detail.recovery_mode && (
            <Menu.Item className="menu-item" disabled={running || transitioning || busy} onSelect={() => onAction('cloneVM')}>
              <CopyPlus size={14} /> {tr('cloneVM')}
            </Menu.Item>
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
          <Menu.Item className="menu-item danger" disabled={running || transitioning || busy} onSelect={onDelete}>
            <Trash size={14} /> {tr('delete')}
          </Menu.Item>
        </Menu.Content>
      </Menu.Portal>
    </Menu.Root>
  )

  // Each fact is said once (docs/ui-audit.md H1); raw upstream values live in
  // "Technical details" at the bottom.
  const diskUsed = !!stats && stats.disk_virtual_bytes > 0 && stats.disk_actual_bytes > 0
  const specs: { label: string; value: string; full?: string; icon: React.ReactNode }[] = detail
    ? [
      { label: tr('factCPU'), value: tr('cores', { n: detail.cpus }), icon: <Cpu size={15} aria-hidden="true" /> },
      { label: tr('factMemory'), value: formatMemory(detail.memory), icon: <MemoryStick size={15} aria-hidden="true" /> },
      { label: tr('factGraphics'), value: graphicsLabel(locale, detail, host) + (detail.displays > 1 ? ` × ${detail.displays}` : ''), icon: <Monitor size={15} aria-hidden="true" /> },
      {
        label: tr('factDisk'),
        value: diskUsed && stats
          ? `${controllerLabel(detail.disk_controller)} · ${formatDiskUsage(stats.disk_actual_bytes, stats.disk_virtual_bytes)}`
          : controllerLabel(detail.disk_controller),
        full: diskUsed && stats
          ? tr('specDiskUsage', { ctl: controllerLabel(detail.disk_controller), used: formatBytes(stats.disk_actual_bytes), max: formatBytes(stats.disk_virtual_bytes) })
          : undefined,
        icon: <HardDrive size={15} aria-hidden="true" />,
      },
      { label: tr('fieldNetwork'), value: detail.network ? (detail.ssh_port > 0 ? `NAT · SSH ${detail.ssh_port}` : 'NAT') : tr('off'), icon: <Network size={15} aria-hidden="true" /> },
      ...(detail.guest_lang ? [{ label: tr('specLang'), value: splitLangLabel('', guestLangLabel(locale, detail.guest_lang)).label, icon: <Globe size={15} aria-hidden="true" /> }] : []),
    ]
    : []

  // QEMU's working set runs a little above the guest's RAM, so the bar is the
  // share of host memory it takes (the label says "host memory").
  const hostBytes = (host.total_ram_gb || 0) * 1024 ** 3
  const cpuPct = running && stats ? Math.min(100, Math.max(0, stats.cpu_percent || 0)) : 0
  const memPct = running && stats && hostBytes > 0 ? Math.min(100, (stats.memory_rss_bytes / hostBytes) * 100) : 0
  const meterTone = (pct: number) => (pct >= 90 ? ' high' : pct >= 75 ? ' warn' : '')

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

  return (
    <div className="page vm-page">
      <section className="vm-hero" aria-labelledby="vm-name">
        <VMScreen thumb={thumb} running={running} startLabel={tr('start')} onStart={state === 'stopped' && !busy ? () => onAction('start') : undefined} />
        <h1 className="vm-hero-name" id="vm-name">{name}</h1>
        <div className={`vm-hero-pill${running ? ' is-running' : state === 'broken' ? ' is-broken' : ''}`}>
          <StatusShape kind={statusKind(state)} />
          <span>{tr(`state_${state}` as I18nKey)}</span>
          {running && stats && stats.uptime_seconds > 0 && <span>· {formatUptime(stats.uptime_seconds, locale)}</span>}
        </div>
        <div className="vm-hero-actions">
          {primary}
          {running && (
            <Button icon={<Square size={13} aria-hidden="true" />} busy={busyAction === 'stop'} disabled={busy} onClick={() => onAction('stop')}>{tr('stop')}</Button>
          )}
          <Tip label={tr('settings')} shortcut="Ctrl+,">
            <Button icon={<Settings size={14} aria-hidden="true" />} disabled={!detail} onClick={onSettings}>{tr('settingsEllipsis')}</Button>
          </Tip>
          {menu}
        </div>
      </section>

      {specs.length > 0 && (
        <div className="vm-spec-card" role="list">
          {specs.map((s) => (
            <Tip key={s.label} label={s.full ? `${s.label}：${s.full}` : `${s.label}：${s.value}`}>
              <div className="vm-spec-cell" role="listitem">
                <span className="vm-spec-icon">{s.icon}</span>
                <span className="vm-spec-val">{s.value}</span>
              </div>
            </Tip>
          ))}
        </div>
      )}

      {running && stats && (
        <div className="vm-telemetry-card">
          <div className="vm-meter">
            <div className="vm-meter-head">
              <span>{tr('statsCPU')}</span>
              <span className="muted">·</span>
              <span>{Math.round(cpuPct)}%</span>
            </div>
            <div className="resource-meter" aria-hidden="true">
              <span className={`meter-fill${meterTone(cpuPct)}`} style={{ transform: `scaleX(${cpuPct / 100})` }} />
            </div>
          </div>
          <div className="vm-meter">
            <div className="vm-meter-head">
              <span>{tr('statsMemory')}</span>
              <span className="muted">·</span>
              <span>{stats.memory_rss_bytes > 0 ? formatBytes(stats.memory_rss_bytes) : '—'}</span>
            </div>
            <div className="resource-meter" aria-hidden="true">
              <span className={`meter-fill${meterTone(memPct)}`} style={{ transform: `scaleX(${memPct / 100})` }} />
            </div>
          </div>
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
        <div className="notice">
          <span className="notice-main">
            <Info size={15} className="notice-icon" aria-hidden="true" />
            <span>
              {tr('pendingTitle')}：
              <span className="mono">{pending.map((p) => `${p.field} ${p.from}→${p.to}`).join(' · ')}</span>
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

      {detail && (detail.has_installer || detail.recovery_mode) && (() => {
        const hasInstaller = detail.has_installer
        const isOffline = hasInstaller && /offline-installer/i.test(detail.installer_path ?? '')
        const badgeKey: I18nKey = !hasInstaller
          ? 'guideKindBuiltIn'
          : isOffline
            ? 'guideKindOffline'
            : 'guideKindOnline'
        return (
        <section className="card" aria-labelledby="guide-title">
          <h2 className="card-title" id="guide-title">
            {tr('guideTitle')}{' '}
            <span className={`badge ${isOffline ? 'badge-ok' : ''}`}>
              {tr(badgeKey)}
            </span>
          </h2>
          {!hasInstaller ? (
            <>
              <ol className="guide-steps">
                <li className="guide-step"><span className="guide-step-num">1</span><span className="guide-step-body">{tr('guideBuiltIn1')}</span></li>
                <li className="guide-step"><span className="guide-step-num">2</span><span className="guide-step-body">{tr('guideBuiltIn2')}</span></li>
                <li className="guide-step"><span className="guide-step-num">3</span><span className="guide-step-body">{tr('guideBuiltIn3')}</span></li>
              </ol>
              <div className="card-foot">
                <Button
                  variant="secondary"
                  icon={<Disc size={14} aria-hidden="true" />}
                  busy={busyAction === 'attachInstaller'}
                  disabled={busy}
                  onClick={() => onAction('attachInstaller')}
                >
                  {tr('attachInstaller')}
                </Button>
                <Button
                  variant={running ? 'primary' : 'secondary'}
                  busy={busyAction === 'finishInstall'}
                  disabled={busy}
                  onClick={() => onAction('finishInstall')}
                >
                  {tr('finishInstall')}
                </Button>
              </div>
            </>
          ) : isOffline ? (
            <>
              <ol className="guide-steps">
                <li className="guide-step"><span className="guide-step-num">1</span><span className="guide-step-body">{tr('guideOffline1')}</span></li>
                <li className="guide-step">
                  <span className="guide-step-num">2</span>
                  <span className="guide-step-body">
                    {tr('guideOffline2')}
                    <div className="cmd-line guide-cmd">
                      <code>{OFFLINE_INSTALL_CMD}</code>
                      <IconButton small label={tr('copy')} icon={<Copy size={14} />} onClick={() => onCopy(OFFLINE_INSTALL_CMD)} />
                      {running && (
                        <IconButton
                          small
                          label={tr('typeIntoVM')}
                          icon={<Keyboard size={14} />}
                          busy={busyAction === 'type'}
                          disabled={busy}
                          onClick={() => onTypeText(OFFLINE_INSTALL_CMD)}
                        />
                      )}
                    </div>
                  </span>
                </li>
                <li className="guide-step"><span className="guide-step-num">3</span><span className="guide-step-body">{tr('guideOffline3')}</span></li>
              </ol>
              <div className="card-foot">
                <Button
                  variant={running ? 'primary' : 'secondary'}
                  busy={busyAction === 'finishInstall'}
                  disabled={busy}
                  onClick={() => onAction('finishInstall')}
                >
                  {tr('finishInstall')}
                </Button>
              </div>
            </>
          ) : (
            <>
              <ol className="guide-steps">
                <li className="guide-step"><span className="guide-step-num">1</span><span className="guide-step-body">{tr('guideStep1')}</span></li>
                <li className="guide-step"><span className="guide-step-num">2</span><span className="guide-step-body">{tr('guideStep2')}</span></li>
                <li className="guide-step"><span className="guide-step-num">3</span><span className="guide-step-body">{tr('guideStep3')}</span></li>
              </ol>
              <div className="card-foot">
                <Button
                  variant={running ? 'primary' : 'secondary'}
                  busy={busyAction === 'finishInstall'}
                  disabled={busy}
                  onClick={() => onAction('finishInstall')}
                >
                  {tr('finishInstall')}
                </Button>
              </div>
            </>
          )}
        </section>
        )
      })()}

      {detail && (() => {
        const tools = !detail.has_installer && !detail.recovery_mode
        if (!tools && detail.ssh_port <= 0) return null
        const gtConnected = stats?.guest_tools_connected ?? detail.guest_tools_connected ?? false
        const gtMountMode = stats?.guest_tools_mount_mode || detail.guest_tools_mount_mode || ''
        const gtSleepActive = stats?.guest_tools_sleep_guard ?? detail.guest_tools_sleep_active ?? false
        const needsUpgrade = gtConnected && (detail.guest_tools_agent_version ?? 0) > 0 && (detail.guest_tools_agent_version ?? 0) < 3
        const gtStatus = gtConnected
          ? [tr('guestToolsConnected'), gtMountMode === 'webdav' ? tr('guestToolsModeWebDAV') : gtMountMode === 'sync' ? tr('guestToolsModeSync') : ''].filter(Boolean).join(' · ')
          : detail.guest_tools_configured ? tr('guestToolsReady') : tr('gtNotInstalledDesc')
        return (
          <section className="section">
            <div className="section-title">{tr('connGroup')}</div>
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
                    <span className="conn-dot" aria-hidden="true">·</span>
                    <span className={`conn-meta${needsUpgrade ? ' warn-text' : ''}`} title={needsUpgrade ? tr('guestToolsUpgradeHint') : gtStatus}>
                      {needsUpgrade ? tr('guestToolsUpgradeHint') : gtStatus}
                    </span>
                  </div>
                  <div className="conn-ctrl">
                    {detail.guest_tools_attached ? (
                      <Button busy={busyAction === 'detachGuestTools'} disabled={busy} onClick={() => onAction('detachGuestTools')}>
                        {tr('detachGuestTools')}
                      </Button>
                    ) : (
                      <Button
                        variant={detail.guest_tools_configured ? 'secondary' : 'primary'}
                        icon={<Disc size={13} aria-hidden="true" />}
                        busy={busyAction === 'attachGuestTools'}
                        disabled={busy}
                        onClick={() => onAction('attachGuestTools')}
                      >
                        {tr('attachGuestTools')}
                      </Button>
                    )}
                  </div>
                </div>
              )}
              {tools && detail.guest_tools_attached && (
                <div className="conn-row">
                  <div className="conn-main">
                    <span className="conn-title">{tr('gtInstallCmd')}</span>
                  </div>
                  <div className="conn-ctrl">
                    <div className="ssh-pill">
                      <code>{GUEST_TOOLS_INSTALL_CMD}</code>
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
                    <span className="conn-dot" aria-hidden="true">·</span>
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
                      <>
                        <span className="conn-dot" aria-hidden="true">·</span>
                        <span className="conn-meta ok-text"><Activity size={12} aria-hidden="true" /> {tr('guestToolsSleepActive')}</span>
                      </>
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

      {detail && (detail.graphics === 'vmware-svga' ? (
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
 * runs, the last frame dimmed with a start button while it is stopped, and
 * the iMac drawing until a frame exists. Each new frame fades in over the
 * previous one.
 */
const VMScreen: React.FC<{ thumb: VMThumbnail | null; running: boolean; startLabel: string; onStart?: () => void }> = ({ thumb, running, startLabel, onStart }) => {
  const prev = useRef<string>('')
  const shown = thumb?.data_url ?? ''
  const under = prev.current !== shown ? prev.current : ''
  useEffect(() => { prev.current = shown }, [shown])
  if (!shown) {
    return (
      <div className="vm-imac-wrap">
        <IMacIcon running={running} />
      </div>
    )
  }
  return (
    <div className="vm-display-unit">
      <div className={`vm-screen${running ? ' is-live' : ' is-idle'}`} style={under ? { backgroundImage: `url(${under})` } : undefined}>
        <img key={thumb?.captured_at} className="vm-screen-img" src={shown} alt="" draggable={false} />
        {running && <span className="vm-screen-live" aria-hidden="true" />}
        {onStart && (
          <button type="button" className="vm-screen-play" aria-label={startLabel} onClick={onStart}>
            <Play size={18} fill="currentColor" aria-hidden="true" />
          </button>
        )}
      </div>
      <div className="vm-display-stand" aria-hidden="true" />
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
