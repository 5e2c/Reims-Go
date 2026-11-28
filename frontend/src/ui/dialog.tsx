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
        // Focus the first form field rather than ✕, so the close tooltip doesn't pop on open.
        onOpenAutoFocus={(e) => {
          const first = (e.currentTarget as HTMLElement | null)?.querySelector<HTMLElement>('input, select, textarea')
          if (first) { e.preventDefault(); first.focus() }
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
