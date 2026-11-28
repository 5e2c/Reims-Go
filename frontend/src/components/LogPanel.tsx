import { ArrowDown, ChevronDown, ChevronUp, Eraser, LoaderCircle, RefreshCw } from 'lucide-react'
import React, { useLayoutEffect, useRef, useState } from 'react'
import { t } from '../i18n'
import { LogLine, activeProgress } from '../lib/logs'
import { Locale } from '../types'
import { Button, IconButton, Tip } from '../ui/controls'

export type LogTab = 'app' | 'serial'

interface Props {
  locale: Locale
  open: boolean
  onToggle: () => void
  tab: LogTab
  onTab: (tab: LogTab) => void
  lines: LogLine[]
  unseenErrors: number
  onClear: () => void
  serialText: string
  showSerial: boolean
  onRefreshSerial: () => void
}

/** Sticks to the bottom until the user scrolls up; offers "jump to latest" then. */
function useStickToBottom(dep: unknown, active: boolean) {
  const ref = useRef<HTMLDivElement>(null)
  const [stuck, setStuck] = useState(true)

  useLayoutEffect(() => {
    const el = ref.current
    if (el && active && stuck) el.scrollTop = el.scrollHeight
  }, [dep, active, stuck])

  const onScroll = () => {
    const el = ref.current
    if (!el) return
    setStuck(el.scrollHeight - el.scrollTop - el.clientHeight < 24)
  }
  const jump = () => {
    const el = ref.current
    if (el) el.scrollTop = el.scrollHeight
    setStuck(true)
  }
  return { ref, stuck, onScroll, jump }
}

export const LogPanel: React.FC<Props> = ({
  locale, open, onToggle, tab, onTab, lines, unseenErrors, onClear, serialText, showSerial, onRefreshSerial,
}) => {
  const tr = (k: Parameters<typeof t>[1]) => t(locale, k)
  const content = tab === 'app' ? lines : serialText
  const { ref, stuck, onScroll, jump } = useStickToBottom(content, open)
  const progress = activeProgress(lines)

  return (
    <div className="logs">
      <div className="logbar">
        {progress && (
          <Tip label={`${progress.source} · ${progress.label}`} side="top">
            <span className="task" tabIndex={0}>
              <LoaderCircle size={14} className="spin" />
              <span className="task-label">{progress.label}</span>
              <span className="progress" aria-hidden="true"><div style={{ width: `${progress.percent}%` }} /></span>
              <span>{Math.round(progress.percent)}%</span>
            </span>
          </Tip>
        )}
        <span className="spacer" />
        {open && (
          <div className="tabs" role="tablist">
            <button type="button" role="tab" className="tab" aria-selected={tab === 'app'} onClick={() => onTab('app')}>
              {tr('logActivity')}
            </button>
            {showSerial && (
              <button type="button" role="tab" className="tab" aria-selected={tab === 'serial'} onClick={() => onTab('serial')}>
                {tr('logSerial')}
              </button>
            )}
          </div>
        )}
        {open && tab === 'app' && lines.length > 0 && (
          <IconButton small tipSide="top" label={tr('clear')} icon={<Eraser size={14} />} onClick={onClear} />
        )}
        {open && tab === 'serial' && (
          <IconButton small tipSide="top" label={tr('refresh')} icon={<RefreshCw size={14} />} onClick={onRefreshSerial} />
        )}
        {!open && unseenErrors > 0 && <span className="badge badge-error" aria-hidden="true">{unseenErrors}</span>}
        <IconButton
          small
          tipSide="top"
          label={open ? tr('collapseLogs') : tr('expandLogs')}
          shortcut="Ctrl+L"
          icon={open ? <ChevronDown size={16} /> : <ChevronUp size={16} />}
          onClick={onToggle}
          aria-expanded={open}
        />
      </div>

      {open && (
        <div className="logs-body-wrap">
          <div className="logs-body" ref={ref} onScroll={onScroll} role="log" aria-live="off">
            {tab === 'app'
              ? (lines.length === 0
                  ? <span className="muted">{tr('logsEmpty')}</span>
                  : lines.map((l) => (
                      <div key={l.id} className={`log-line ${l.level}`}>
                        <span className="log-ts">{l.ts}</span>
                        <span className="log-src">{l.source}</span>
                        <span className="log-msg">{l.line}</span>
                      </div>
                    )))
              : (serialText || <span className="muted">{tr('logsEmpty')}</span>)}
          </div>
          {!stuck && (
            <Button className="jump-latest" icon={<ArrowDown size={14} />} onClick={jump}>
              {tr('jumpLatest')}
            </Button>
          )}
        </div>
      )}
    </div>
  )
}
