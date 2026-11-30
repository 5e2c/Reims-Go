import * as RDialog from '@radix-ui/react-dialog'
import { X } from 'lucide-react'
import React from 'react'
import { IconButton } from './controls'

interface Props {
  title: string
  subtitle?: string
  closeLabel: string
  /** While false, Esc / outside click / ✕ are ignored (e.g. during a create). */
  dismissable?: boolean
  onClose: () => void
  /** Extra class on the dialog box, e.g. a wider variant. */
  className?: string
  children: React.ReactNode
}

/** Modal frame: head with title and ✕; children supply body/steps/foot sections. */
export const Modal: React.FC<Props> = ({ title, subtitle, closeLabel, dismissable = true, onClose, className, children }) => (
  <RDialog.Root open onOpenChange={(open) => { if (!open && dismissable) onClose() }}>
    <RDialog.Portal>
      <RDialog.Overlay className="overlay" />
      <RDialog.Content
        className={className ? `dialog ${className}` : 'dialog'}
        onInteractOutside={(e) => e.preventDefault()}
        // Focus the first enabled form field, or the dialog container itself when there is
        // none, so the top-right ✕ close button's tooltip never pops on open.
        onOpenAutoFocus={(e) => {
          const root = e.currentTarget as HTMLElement | null
          if (!root) return
          e.preventDefault()
          const first = root.querySelector<HTMLElement>(
            'input:not(:disabled):not([type="hidden"]):not([type="radio"]:not(:checked)), select:not(:disabled), textarea:not(:disabled)',
          )
          if (first) {
            first.focus({ preventScroll: true })
          }
          if (!root.contains(document.activeElement)) {
            root.focus({ preventScroll: true })
          }
        }}
      >
        <div className="dialog-head">
          <div>
            <RDialog.Title className="dialog-title">{title}</RDialog.Title>
            {subtitle ? <RDialog.Description className="dialog-desc">{subtitle}</RDialog.Description> : <RDialog.Description />}
          </div>
          <RDialog.Close asChild>
            <IconButton label={closeLabel} icon={<X size={16} />} disabled={!dismissable} />
          </RDialog.Close>
        </div>
        {children}
      </RDialog.Content>
    </RDialog.Portal>
  </RDialog.Root>
)
