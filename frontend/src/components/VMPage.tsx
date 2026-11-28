import * as Menu from '@radix-ui/react-dropdown-menu'
import {
  Activity,
  Archive,
  ChevronRight,
  Copy,
  CopyPlus,
  Cpu,
  Disc,
  Ellipsis,
  FolderOpen,
  HardDrive,
  Keyboard,
  LifeBuoy,
  MemoryStick,
  Play,
  Power,
  RotateCw,
  Settings,
  Square,
  Terminal,
  Trash,
  Upload,
} from 'lucide-react'
import React from 'react'
import { I18nKey, t } from '../i18n'
import { controllerLabel, formatBytes, formatMemory, formatUptime, graphicsLabel, sshCommand } from '../lib/format'
import { HostReport, Locale, PendingChange, VMDetail, VMStats } from '../types'
import { Button, IconButton, StatusShape, Tip, statusKind } from '../ui/controls'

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
  locale, name, state, detail, stats, host, pending, busyAction, onAction, onSettings, onDelete, onViewLogs, onCopy, onTypeText, onToggleBorderless, onTogglePreventSleep, onDeliverFile,
}) => {
  const tr = (k: I18nKey, v?: Record<string, string | number>) => t(locale, k, v)
  const busy = busyAction !== undefined
  const running = state === 'running'
  const transitioning = state === 'starting' || state === 'stopping'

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

  return (
    <div className="page">
      <header className="page-head">
        <div className="page-title">
          <h1>{locale === 'zh-CN' ? '关于此虚拟机' : 'About This VM'}</h1>
        </div>
        <div className="actions">
          {primary}
          {running && (
            <IconButton label={tr('stop')} icon={<Square size={14} />} busy={busyAction === 'stop'} disabled={busy} onClick={() => onAction('stop')} />
          )}
          <IconButton label={tr('settings')} shortcut="Ctrl+," icon={<Settings size={15} />} disabled={!detail} onClick={onSettings} />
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
        </div>
      </header>

      <div className="vm-hero">
        <IMacIcon running={running} />
        <div className="vm-hero-name">{name}</div>
        <span className="vm-hero-pill">
          <StatusShape kind={statusKind(state)} />
          {tr(`state_${state}` as I18nKey)}
        </span>
      </div>

      {stats && (running || stats.disk_virtual_bytes > 0) && (() => {
        const cpuPct = Math.min(100, Math.max(0, stats.cpu_percent || 0))
        const diskPct = stats.disk_virtual_bytes > 0
          ? Math.min(100, Math.round((stats.disk_actual_bytes / stats.disk_virtual_bytes) * 100))
          : 0
        return (
          <div className="resource-bar" aria-label="VM resource telemetry">
            <div className="resource-cell">
              <div className="resource-label">
                <span><Cpu size={12} style={{ verticalAlign: -1, marginRight: 4 }} />{tr('statsCPU')}</span>
                {running && stats.uptime_seconds > 0 && <span>{formatUptime(stats.uptime_seconds, locale)}</span>}
              </div>
              <div className="resource-value">{running ? `${cpuPct.toFixed(1)}%` : '—'}</div>
              <div className="resource-meter"><span style={{ width: running ? `${cpuPct}%` : '0%' }} /></div>
            </div>
            <div className="resource-cell">
              <div className="resource-label">
                <span><MemoryStick size={12} style={{ verticalAlign: -1, marginRight: 4 }} />{tr('statsMemory')}</span>
                {detail && <span>{formatMemory(detail.memory)}</span>}
              </div>
              <div className="resource-value">
                {running && stats.memory_rss_bytes > 0 ? formatBytes(stats.memory_rss_bytes) : '—'}
              </div>
              <div className="resource-sub">
                {running && stats.memory_private_bytes > 0
                  ? `Private ${formatBytes(stats.memory_private_bytes)}`
                  : detail ? formatMemory(detail.memory) : '—'}
              </div>
            </div>
            <div className="resource-cell">
              <div className="resource-label">
                <span><HardDrive size={12} style={{ verticalAlign: -1, marginRight: 4 }} />{tr('statsDisk')}</span>
                {stats.disk_virtual_bytes > 0 && <span>{diskPct}%</span>}
              </div>
              <div className="resource-value">
                {stats.disk_actual_bytes > 0 ? formatBytes(stats.disk_actual_bytes) : '—'}
              </div>
              {stats.disk_virtual_bytes > 0 ? (
                <>
                  <div className="resource-sub">
                    {tr('statsDiskSub', { actual: formatBytes(stats.disk_actual_bytes), virtual: formatBytes(stats.disk_virtual_bytes) })}
                  </div>
                  <div className="resource-meter"><span style={{ width: `${diskPct}%` }} /></div>
                </>
              ) : null}
            </div>
          </div>
        )
      })()}

      {state === 'broken' && <div className="notice notice-error">{tr('brokenHint')}</div>}

      {pending.length > 0 && (
        <div className="notice">
          <span>
            {tr('pendingTitle')}：
            <span className="mono">{pending.map((p) => `${p.field} ${p.from}→${p.to}`).join(' · ')}</span>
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
          <span>{tr('diagExternalDriveWarn', { dir: host.data_root })}</span>
        </div>
      )}

      {(host.memory_load_pct ?? 0) >= 85 && (
        <div className="notice">
          <span>{tr('diagHighMemWarn', { pct: host.memory_load_pct ?? 0 })}</span>
        </div>
      )}

      {detail && !detail.has_installer && detail.disk_controller === 'ahci' && (
        <div className="notice">
          <span>{tr('diagAhciUpgradeHint')}</span>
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
              <ol className="steps">
                <li>{tr('guideBuiltIn1')}</li>
                <li>{tr('guideBuiltIn2')}</li>
                <li>{tr('guideBuiltIn3')}</li>
              </ol>
              <div className="card-foot">
                <Button
                  variant="secondary"
                  icon={<Disc size={14} />}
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
              <ol className="steps">
                <li>{tr('guideOffline1')}</li>
                <li>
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
                </li>
                <li>{tr('guideOffline3')}</li>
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
              <ol className="steps">
                <li>{tr('guideStep1')}</li>
                <li>{tr('guideStep2')}</li>
                <li>{tr('guideStep3')}</li>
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

      {detail && !detail.has_installer && !detail.recovery_mode && (() => {
        const gtConnected = stats?.guest_tools_connected ?? detail.guest_tools_connected ?? false
        const gtMountMode = stats?.guest_tools_mount_mode || detail.guest_tools_mount_mode || ''
        const gtSleepActive = stats?.guest_tools_sleep_guard ?? detail.guest_tools_sleep_active ?? false
        const needsUpgrade = gtConnected && (detail.guest_tools_agent_version ?? 0) > 0 && (detail.guest_tools_agent_version ?? 0) < 2
        return (
        <section className="card" aria-labelledby="guest-tools-title">
          <h2 className="card-title" id="guest-tools-title">
            {tr('guestToolsTitle')}{' '}
            <span className={`badge ${gtConnected ? 'badge-ok' : ''}`}>
              {tr(
                gtConnected
                  ? 'guestToolsConnected'
                  : detail.guest_tools_configured
                    ? 'guestToolsReady'
                    : 'guestToolsNotInstalled',
              )}
            </span>
            {gtConnected && gtMountMode === 'webdav' && (
              <span className="badge badge-ok" style={{ marginLeft: 6 }}>{tr('guestToolsModeWebDAV')}</span>
            )}
            {gtConnected && gtMountMode === 'sync' && (
              <span className="badge" style={{ marginLeft: 6 }}>{tr('guestToolsModeSync')}</span>
            )}
            {gtSleepActive && (
              <span className="badge badge-accent" style={{ marginLeft: 6 }}>
                <Activity size={10} style={{ verticalAlign: -1, marginRight: 3 }} />
                {tr('guestToolsSleepActive')}
              </span>
            )}
          </h2>
          <p className="hint" style={{ margin: '0 0 10px' }}>
            {tr('guestTools2Desc')}
          </p>
          {needsUpgrade && (
            <div className="notice" style={{ marginBottom: 10 }}>
              <span>{tr('guestToolsUpgradeHint')}</span>
            </div>
          )}
          <div className="gt-toggle-row">
            <div className="gt-toggle-main">
              <span className="gt-toggle-title">{tr('guestToolsPreventSleep')}</span>
              <span className="hint">{tr('guestToolsPreventSleepSub')}</span>
            </div>
            <label className="switch">
              <input
                type="checkbox"
                aria-label={tr('guestToolsPreventSleep')}
                checked={!!detail.guest_tools_prevent_sleep}
                onChange={(e) => onTogglePreventSleep(e.target.checked)}
              />
              <span className="slider" />
            </label>
          </div>
          {detail.guest_tools_attached && (
            <div style={{ marginBottom: 10 }}>
              <div className="hint" style={{ marginBottom: 6 }}>{tr('guestToolsInstallHint')}</div>
              <div className="cmd-line guide-cmd">
                <code>{GUEST_TOOLS_INSTALL_CMD}</code>
                <IconButton small label={tr('copy')} icon={<Copy size={14} />} onClick={() => onCopy(GUEST_TOOLS_INSTALL_CMD)} />
                {running && (
                  <IconButton
                    small
                    label={tr('typeIntoVM')}
                    icon={<Keyboard size={14} />}
                    busy={busyAction === 'type'}
                    disabled={busy}
                    onClick={() => onTypeText(GUEST_TOOLS_INSTALL_CMD)}
                  />
                )}
              </div>
            </div>
          )}
          <div className="card-foot">
            <Button
              variant="secondary"
              icon={<Upload size={14} />}
              disabled={busy}
              onClick={onDeliverFile}
            >
              {tr('deliverFile')}
            </Button>
            <Button
              variant="secondary"
              icon={<FolderOpen size={14} />}
              disabled={busy}
              onClick={() => onAction('openSharedFolder')}
            >
              {tr('openSharedFolder')}
            </Button>
            {detail.guest_tools_attached ? (
              <Button
                variant="secondary"
                busy={busyAction === 'detachGuestTools'}
                disabled={busy}
                onClick={() => onAction('detachGuestTools')}
              >
                {tr('detachGuestTools')}
              </Button>
            ) : (
              <Button
                variant={detail.guest_tools_configured ? 'secondary' : 'primary'}
                icon={<Disc size={14} />}
                busy={busyAction === 'attachGuestTools'}
                disabled={busy}
                onClick={() => onAction('attachGuestTools')}
              >
                {tr('attachGuestTools')}
              </Button>
            )}
          </div>
        </section>
        )
      })()}

      {detail && detail.ssh_port > 0 && (
        <div className="cmd-line">
          <Terminal size={16} aria-hidden="true" />
          <code>{sshCommand(detail.ssh_port)}</code>
          <IconButton small label={tr('copy')} icon={<Copy size={14} />} onClick={() => onCopy(sshCommand(detail.ssh_port))} />
        </div>
      )}

      {detail && (
        <div className="tahoe-group">
          <div className="tahoe-row">
            <span className="tahoe-label">{locale === 'zh-CN' ? '名称' : 'Name'}</span>
            <span className="tahoe-value">{name}</span>
          </div>
          <div className="tahoe-row">
            <span className="tahoe-label">{tr('factCPU')}</span>
            <span className="tahoe-value">{tr('cores', { n: detail.cpus })}{detail.cpu_model ? ` · ${detail.cpu_model}` : ''}</span>
          </div>
          <div className="tahoe-row">
            <span className="tahoe-label">{tr('factGraphics')}</span>
            <span className="tahoe-value">{graphicsLabel(locale, detail, host)}</span>
          </div>
          <div className="tahoe-row">
            <span className="tahoe-label">{tr('factMemory')}</span>
            <span className="tahoe-value">{formatMemory(detail.memory)}</span>
          </div>
          <div className="tahoe-row">
            <span className="tahoe-label">{tr('factDisk')}</span>
            <span className="tahoe-value">{controllerLabel(detail.disk_controller)}</span>
          </div>
          <div className="tahoe-row">
            <span className="tahoe-label">{tr('fieldNetwork')}</span>
            <span className="tahoe-value">{detail.network_summary || tr('off')}</span>
          </div>
        </div>
      )}

      {detail && (
        <section className="section">
          <div className="section-title">macOS</div>
          <div className="tahoe-group">
            <div className="tahoe-row">
              <span className="tahoe-label">
                <span className="tahoe-orb" aria-hidden="true" />
                macOS Tahoe
              </span>
              <span className="tahoe-value">{detail.kind || 'x86-64 WHPX'}</span>
            </div>
          </div>
        </section>
      )}

      {detail && (
        <section className="section">
          <div className="section-title">{tr('fieldDisplays')}</div>
          <div className="tahoe-group">
            <div className="tahoe-row">
              <span className="tahoe-label">
                <span className="tahoe-display-icon" aria-hidden="true" />
                {locale === 'zh-CN' ? '虚拟显示器' : 'Virtual Display'}
              </span>
              <span className="tahoe-value">
                {detail.displays} × {detail.resolution} · {detail.capture ? (locale === 'zh-CN' ? '输入捕获' : 'Input capture') : (locale === 'zh-CN' ? '自由指针' : 'Free pointer')}
              </span>
            </div>
            <div className="tahoe-row">
              <span className="tahoe-label">{tr('fullscreenLaunch')}</span>
              <label className="switch">
                <input
                  type="checkbox"
                  aria-label={tr('fullscreenLaunch')}
                  checked={!!detail.borderless}
                  onChange={(e) => onToggleBorderless(e.target.checked)}
                />
                <span className="slider" />
              </label>
            </div>
          </div>
          <div className="shortcut-bar" style={{ marginTop: 8 }}>
            <span className="shortcut-item">
              <kbd>Ctrl+Alt+Enter</kbd> {tr('shortcutBarFullscreen')}
            </span>
            {detail.capture && (
              <span className="shortcut-item">
                <kbd>Ctrl+Alt+G</kbd> {tr('shortcutBarRelease')}
              </span>
            )}
          </div>
        </section>
      )}

      {detail && (
        <details className="tech">
          <summary><ChevronRight size={14} /> {tr('techInfo')}</summary>
          <dl className="kv-list">
            <dt>{tr('fieldKind')}</dt><dd>{detail.kind || '—'}</dd>
            <dt>{tr('fieldCPUModel')}</dt><dd className="mono">{detail.cpu_model || 'auto'}</dd>
            <dt>{tr('fieldDisk')}</dt><dd className="mono">{detail.disk}</dd>
            <dt>{tr('fieldController')}</dt><dd>{detail.disk_controller}</dd>
            <dt>{tr('fieldGraphicsBackend')}</dt><dd>{detail.graphics}</dd>
            {detail.gpu && detail.gpu !== 'auto' && (<><dt>{tr('fieldICD')}</dt><dd className="mono">{detail.gpu}</dd></>)}
            <dt>{tr('fieldAudio')}</dt><dd>{detail.audio_raw || tr('off')}</dd>
            <dt>{tr('fieldDir')}</dt><dd className="mono">{detail.directory}</dd>
          </dl>
        </details>
      )}
    </div>
  )
}

const IMacIcon: React.FC<{ running: boolean }> = ({ running }) => (
  <svg className="vm-imac-svg" viewBox="0 0 120 96" fill="none" aria-hidden="true">
    <defs>
      <linearGradient id="tahoeScreenOn" x1="16" y1="8" x2="104" y2="62" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stopColor="#4ec2ff" />
        <stop offset="55%" stopColor="#1e88e5" />
        <stop offset="100%" stopColor="#0f55b8" />
      </linearGradient>
      <linearGradient id="tahoeScreenOff" x1="16" y1="8" x2="104" y2="62" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stopColor="#2c2e35" />
        <stop offset="100%" stopColor="#18191e" />
      </linearGradient>
      <linearGradient id="imacChin" x1="12" y1="62" x2="108" y2="74" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stopColor="#e8eaee" />
        <stop offset="100%" stopColor="#d4d7dd" />
      </linearGradient>
      <linearGradient id="imacStand" x1="50" y1="73" x2="70" y2="90" gradientUnits="userSpaceOnUse">
        <stop offset="0%" stopColor="#c4c8cf" />
        <stop offset="100%" stopColor="#e2e5ea" />
      </linearGradient>
    </defs>
    <path d="M51 73H69L72 88H48L51 73Z" fill="url(#imacStand)" />
    <rect x="42" y="87" width="36" height="3.5" rx="1.75" fill="#cfd3da" />
    <rect x="10" y="6" width="100" height="68" rx="6" fill="#1d1e22" />
    <path d="M10 61H110V68C110 71.3137 107.314 74 104 74H16C12.6863 74 10 71.3137 10 68V61Z" fill="url(#imacChin)" />
    <rect x="13.5" y="9.5" width="93" height="49" rx="2.5" fill={running ? 'url(#tahoeScreenOn)' : 'url(#tahoeScreenOff)'} />
    {running && (
      <path d="M13.5 47C34 39 58 49 78 41C92 35.5 100 37 106.5 39V58.5H13.5V47Z" fill="rgba(255,255,255,0.18)" />
    )}
    <circle cx="60" cy="67.5" r="1.8" fill="#8e9299" />
  </svg>
)
