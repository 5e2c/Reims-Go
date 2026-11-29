import * as Ctx from '@radix-ui/react-context-menu'
import { AppWindow, Camera, CopyPlus, Cpu, Download, FolderOpen, Monitor, Play, Plus, Power, RotateCw, Settings, Square, Trash } from 'lucide-react'
import React, { useEffect, useRef, useState } from 'react'
import { I18nKey, t } from '../i18n'
import { Locale, VMListItem } from '../types'
import { IconButton, StatusShape, Tip, statusKind } from '../ui/controls'
import { api } from '../wails'
import { VMAction } from './VMPage'

export const HOST_ID = '__host__'
export const INSTALLERS_ID = '__installers__'
export const SETTINGS_ID = '__settings__'

interface Props {
  locale: Locale
  vms: VMListItem[]
  transitions: Record<string, string>
  selected: string
  hostReady: boolean
  onSelect: (id: string) => void
  /** VM name → display name (its note); empty or missing shows the name. */
  displayNames?: Record<string, string>
  /** Double-click on a VM: its main action (start, or show its window). */
  onActivate?: (name: string) => void
  onNew: () => void
  onVMContextAction?: (name: string, action: VMAction | 'settings') => void
  /** An installer download is running (busy dot on the Installers entry). */
  downloading?: boolean
}

/**
 * Each VM's last screen as its sidebar icon, so several VMs are told apart at
 * a glance. Fetched once per VM and again when its state changes; never polled.
 */
function useVMIcons(vms: VMListItem[], transitions: Record<string, string>) {
  const [icons, setIcons] = useState<Record<string, string>>({})
  const key = vms.map((v) => `${v.name}:${transitions[v.name] ?? v.state}`).join('|')
  useEffect(() => {
    let live = true
    for (const vm of vms) {
      api.GetVMThumbnail(vm.name)
        .then((th) => { if (live && th.data_url) setIcons((m) => (m[vm.name] === th.data_url ? m : { ...m, [vm.name]: th.data_url })) })
        .catch(() => {})
    }
    return () => { live = false }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key])
  return icons
}

export const Sidebar: React.FC<Props> = ({
  locale, vms, transitions, selected, hostReady, onSelect, displayNames = {}, onActivate, onNew, onVMContextAction, downloading,
}) => {
  const tr = (k: I18nKey) => t(locale, k)
  const listRef = useRef<HTMLDivElement>(null)
  const ids = [...vms.map((v) => v.name), INSTALLERS_ID, HOST_ID, SETTINGS_ID]
  const icons = useVMIcons(vms, transitions)

  // Listbox keyboard model: ↑/↓/Home/End move selection and focus together.
  const onKeyDown = (e: React.KeyboardEvent) => {
    const idx = ids.indexOf(selected)
    let next = -1
    if (e.key === 'ArrowDown') next = Math.min(ids.length - 1, idx + 1)
    else if (e.key === 'ArrowUp') next = Math.max(0, idx - 1)
    else if (e.key === 'Home') next = 0
    else if (e.key === 'End') next = ids.length - 1
    if (next < 0) return
    e.preventDefault()
    onSelect(ids[next])
    listRef.current?.querySelector<HTMLElement>(`[data-id="${CSS.escape(ids[next])}"]`)?.focus()
  }

  const navBtn = (
    id: string,
    label: string,
    icon: React.ReactNode,
    badgeClass: string,
    stateLabel: string,
    kind: ReturnType<typeof statusKind> | null,
    onDoubleClick?: () => void,
  ) => (
    <button
      key={id}
      type="button"
      role="option"
      data-id={id}
      className="nav-item"
      aria-selected={selected === id}
      aria-label={stateLabel ? `${label}，${stateLabel}` : label}
      tabIndex={selected === id ? 0 : -1}
      onClick={() => onSelect(id)}
      onDoubleClick={onDoubleClick}
    >
      <span className={`nav-icon-badge ${badgeClass}`} aria-hidden="true">{icon}</span>
      <span className="nav-label">{label}</span>
      {kind && (
        <Tip label={stateLabel} side="right">
          <span className="hstack"><StatusShape kind={kind} /></span>
        </Tip>
      )}
    </button>
  )

  return (
    <div className="sidebar-wrap">
      <aside className="sidebar">
        <div className="sidebar-head">
          <span>{tr('sidebarVMs')}</span>
          <IconButton small label={tr('newVM')} shortcut="Ctrl+N" icon={<Plus size={15} />} onClick={onNew} tipSide="right" />
        </div>
        <div className="nav" role="listbox" aria-label={tr('sidebarVMs')} ref={listRef} onKeyDown={onKeyDown}>
          {vms.length === 0 && <div className="nav-empty">{tr('emptyVMs')}</div>}
          {vms.map((vm) => {
            const st = transitions[vm.name] ?? vm.state
            const running = st === 'running'
            const stopped = st === 'stopped'
            const transitioning = st === 'starting' || st === 'stopping'
            const src = icons[vm.name]
            const trigger = navBtn(
              vm.name,
              displayNames[vm.name] || vm.name,
              src ? <img src={src} alt="" draggable={false} /> : <Monitor size={13} />,
              src ? 'nav-icon-thumb' : 'nav-icon-vm',
              t(locale, `state_${st}` as I18nKey),
              statusKind(st),
              onActivate ? () => onActivate(vm.name) : undefined,
            )
            if (!onVMContextAction) return trigger
            return (
              <Ctx.Root key={vm.name}>
                <Ctx.Trigger asChild>{trigger}</Ctx.Trigger>
                <Ctx.Portal>
                  <Ctx.Content className="menu">
                    {stopped && (
                      <Ctx.Item className="menu-item" onSelect={() => onVMContextAction(vm.name, 'start')}>
                        <Play size={14} /> {tr('start')}
                      </Ctx.Item>
                    )}
                    {running && (
                      <>
                        <Ctx.Item className="menu-item" onSelect={() => onVMContextAction(vm.name, 'focus')}>
                          <AppWindow size={14} /> {tr('showWindow')}
                        </Ctx.Item>
                        <Ctx.Item className="menu-item" onSelect={() => onVMContextAction(vm.name, 'screenshot')}>
                          <Camera size={14} /> {tr('copyScreenshot')}
                        </Ctx.Item>
                        <Ctx.Item className="menu-item" onSelect={() => onVMContextAction(vm.name, 'stop')}>
                          <Square size={14} /> {tr('stop')}
                        </Ctx.Item>
                        <Ctx.Item className="menu-item" onSelect={() => onVMContextAction(vm.name, 'restart')}>
                          <RotateCw size={14} /> {tr('restart')}
                        </Ctx.Item>
                      </>
                    )}
                    {(running || transitioning) && (
                      <Ctx.Item className="menu-item danger" onSelect={() => onVMContextAction(vm.name, 'forceStop')}>
                        <Power size={14} /> {tr('forceStop')}
                      </Ctx.Item>
                    )}
                    <Ctx.Separator className="menu-sep" />
                    <Ctx.Item className="menu-item" onSelect={() => onVMContextAction(vm.name, 'settings')}>
                      <Settings size={14} /> {tr('settingsEllipsis')}
                    </Ctx.Item>
                    <Ctx.Item className="menu-item" onSelect={() => onVMContextAction(vm.name, 'openSharedFolder')}>
                      <FolderOpen size={14} /> {tr('openSharedFolder')}
                    </Ctx.Item>
                    {stopped && (
                      <Ctx.Item className="menu-item" onSelect={() => onVMContextAction(vm.name, 'cloneVM')}>
                        <CopyPlus size={14} /> {tr('cloneVM')}
                      </Ctx.Item>
                    )}
                    <Ctx.Item className="menu-item" onSelect={() => onVMContextAction(vm.name, 'openFolder')}>
                      <FolderOpen size={14} /> {tr('openFolder')}
                    </Ctx.Item>
                    <Ctx.Separator className="menu-sep" />
                    <Ctx.Item className="menu-item danger" disabled={running || transitioning} onSelect={() => onVMContextAction(vm.name, 'delete')}>
                      <Trash size={14} /> {tr('delete')}
                    </Ctx.Item>
                  </Ctx.Content>
                </Ctx.Portal>
              </Ctx.Root>
            )
          })}
          <div className="sidebar-sep" role="presentation" />
          <div className="sidebar-section-label" aria-hidden="true">{tr('sidebarSystem')}</div>
          {navBtn(
            INSTALLERS_ID,
            tr('sidebarInstallers'),
            <Download size={13} />,
            'nav-icon-installers',
            downloading ? tr('state_starting') : '',
            downloading ? 'busy' : null,
          )}
          {navBtn(
            HOST_ID,
            tr('sidebarHost'),
            <Cpu size={13} />,
            'nav-icon-host',
            tr(hostReady ? 'hostReady' : 'hostNeedsAction'),
            hostReady ? 'running' : 'warn',
          )}
          {navBtn(
            SETTINGS_ID,
            tr('sidebarSettings'),
            <Settings size={13} />,
            'nav-icon-settings',
            '',
            null,
          )}
        </div>
      </aside>
    </div>
  )
}
