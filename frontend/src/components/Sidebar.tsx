import { Cpu, Download, Monitor, Plus, Settings } from 'lucide-react'
import React, { useEffect, useRef, useState } from 'react'
import { I18nKey, t } from '../i18n'
import { Locale, VMListItem } from '../types'
import { IconButton, StatusShape, Tip, statusKind } from '../ui/controls'
import { api } from '../wails'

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
  /** Double-click on a VM: its main action (start, or show its window). */
  onActivate?: (name: string) => void
  onNew: () => void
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

export const Sidebar: React.FC<Props> = ({ locale, vms, transitions, selected, hostReady, onSelect, onActivate, onNew, downloading }) => {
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

  const item = (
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
          <span>{t(locale, 'sidebarVMs')}</span>
          <IconButton small label={t(locale, 'newVM')} shortcut="Ctrl+N" icon={<Plus size={15} />} onClick={onNew} tipSide="right" />
        </div>
        <div className="nav" role="listbox" aria-label={t(locale, 'sidebarVMs')} ref={listRef} onKeyDown={onKeyDown}>
          {vms.length === 0 && <div className="nav-empty">{t(locale, 'emptyVMs')}</div>}
          {vms.map((vm) => {
            const st = transitions[vm.name] ?? vm.state
            const src = icons[vm.name]
            return item(
              vm.name,
              vm.name,
              src ? <img src={src} alt="" draggable={false} /> : <Monitor size={13} />,
              src ? 'nav-icon-thumb' : 'nav-icon-vm',
              t(locale, `state_${st}` as I18nKey),
              statusKind(st),
              onActivate ? () => onActivate(vm.name) : undefined,
            )
          })}
          <div className="sidebar-sep" role="presentation" />
          <div className="sidebar-section-label" aria-hidden="true">{t(locale, 'sidebarSystem')}</div>
          {item(
            INSTALLERS_ID,
            t(locale, 'sidebarInstallers'),
            <Download size={13} />,
            'nav-icon-installers',
            downloading ? t(locale, 'state_starting') : '',
            downloading ? 'busy' : null,
          )}
          {item(
            HOST_ID,
            t(locale, 'sidebarHost'),
            <Cpu size={13} />,
            'nav-icon-host',
            t(locale, hostReady ? 'hostReady' : 'hostNeedsAction'),
            hostReady ? 'running' : 'warn',
          )}
          {item(
            SETTINGS_ID,
            t(locale, 'sidebarSettings'),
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
