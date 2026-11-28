import * as Menu from '@radix-ui/react-dropdown-menu'
import {
  ChevronRight,
  Copy,
  Cpu,
  Ellipsis,
  FolderOpen,
  Gpu,
  HardDrive,
  MemoryStick,
  Play,
  Power,
  RotateCw,
  Settings,
  Square,
  Terminal,
  Trash,
} from 'lucide-react'
import React from 'react'
import { I18nKey, t } from '../i18n'
import { controllerLabel, formatMemory, graphicsLabel, sshCommand } from '../lib/format'
import { HostReport, Locale, PendingChange, VMDetail } from '../types'
import { Button, IconButton, StatusShape, Tip, statusKind } from '../ui/controls'

export type VMAction = 'start' | 'stop' | 'forceStop' | 'restart' | 'eject' | 'delete' | 'openFolder'

interface Props {
  locale: Locale
  name: string
  state: string
  detail: VMDetail | null
  host: HostReport
  pending: PendingChange[]
  busyAction?: VMAction
  onAction: (action: VMAction) => void
  onSettings: () => void
  onDelete: () => void
  onViewLogs: () => void
  onCopy: (text: string) => void
}

export const VMPage: React.FC<Props> = ({
  locale, name, state, detail, host, pending, busyAction, onAction, onSettings, onDelete, onViewLogs, onCopy,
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
          <h1>{name}</h1>
          <span className="state-text">
            <StatusShape kind={statusKind(state)} />
            {tr(`state_${state}` as I18nKey)}
          </span>
        </div>
        <div className="actions">
          {primary}
          {running && (
            <IconButton label={tr('stop')} icon={<Square size={15} />} busy={busyAction === 'stop'} disabled={busy} onClick={() => onAction('stop')} />
          )}
          <IconButton label={tr('settings')} shortcut="Ctrl+," icon={<Settings size={16} />} disabled={!detail} onClick={onSettings} />
          <Menu.Root>
            <Tip label={tr('more')}>
              <Menu.Trigger asChild>
                <button type="button" className="icon-btn" aria-label={tr('more')}>
                  <Ellipsis size={16} />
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
                {(running || transitioning) && (
                  <Menu.Item className="menu-item danger" disabled={busyAction === 'forceStop'} onSelect={() => onAction('forceStop')}>
                    <Power size={14} /> {tr('forceStop')}
                  </Menu.Item>
                )}
                <Menu.Item className="menu-item" onSelect={() => onAction('openFolder')}>
                  <FolderOpen size={14} /> {tr('openFolder')}
                </Menu.Item>
                <Menu.Item className="menu-item" onSelect={onViewLogs}>
                  <Terminal size={14} /> {tr('viewLogs')}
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

      {detail?.has_installer && (
        <section className="card" aria-labelledby="guide-title">
          <h2 className="card-title" id="guide-title">{tr('guideTitle')}</h2>
          <ol className="steps">
            <li>{tr('guideStep1')}</li>
            <li>{tr('guideStep2')}</li>
            <li>{tr('guideStep3')}</li>
          </ol>
          <div className="card-foot">
            <Button
              variant={running ? 'primary' : 'secondary'}
              busy={busyAction === 'eject'}
              disabled={busy}
              onClick={() => onAction('eject')}
            >
              {tr('eject')}
            </Button>
          </div>
        </section>
      )}

      {detail && detail.ssh_port > 0 && (
        <div className="cmd-line">
          <Terminal size={16} aria-hidden="true" />
          <code>{sshCommand(detail.ssh_port)}</code>
          <IconButton small label={tr('copy')} icon={<Copy size={14} />} onClick={() => onCopy(sshCommand(detail.ssh_port))} />
        </div>
      )}

      {detail && (
        <div className="facts">
          <Fact label={tr('factCPU')} icon={<Cpu size={16} />} value={tr('cores', { n: detail.cpus })} />
          <Fact label={tr('factMemory')} icon={<MemoryStick size={16} />} value={formatMemory(detail.memory)} />
          <Fact label={tr('factDisk')} icon={<HardDrive size={16} />} value={controllerLabel(detail.disk_controller)} />
          <Fact label={tr('factGraphics')} icon={<Gpu size={16} />} value={graphicsLabel(locale, detail, host)} />
        </div>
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
            <dt>{tr('fieldDisplays')}</dt><dd>{detail.displays} × {detail.resolution}</dd>
            <dt>{tr('fieldNetwork')}</dt><dd>{detail.network_summary || tr('off')}</dd>
            <dt>{tr('fieldAudio')}</dt><dd>{detail.audio_raw || tr('off')}</dd>
            <dt>{tr('fieldDir')}</dt><dd className="mono">{detail.directory}</dd>
          </dl>
        </details>
      )}
    </div>
  )
}

const Fact: React.FC<{ label: string; icon: React.ReactNode; value: string }> = ({ label, icon, value }) => (
  <Tip label={label}>
    <span className="fact" tabIndex={0} aria-label={`${label}：${value}`}>
      {icon}
      {value}
    </span>
  </Tip>
)
