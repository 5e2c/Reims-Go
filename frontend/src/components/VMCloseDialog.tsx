import * as Alert from '@radix-ui/react-alert-dialog'
import React from 'react'
import { t } from '../i18n'
import type { Locale } from '../types'
import { Button } from '../ui/controls'

interface Props {
  locale: Locale
  name: string
  canSuspend: boolean
  busy: boolean
  onStop: () => void
  onSuspend: () => void
  onCancel: () => void
}

export const VMCloseDialog: React.FC<Props> = ({ locale, name, canSuspend, busy, onStop, onSuspend, onCancel }) => (
  <Alert.Root open onOpenChange={(open) => { if (!open) onCancel() }}>
    <Alert.Portal>
      <Alert.Overlay className="overlay" />
      <Alert.Content className="dialog sm">
        <div className="dialog-body">
          <Alert.Title className="dialog-title">{t(locale, 'vmCloseTitle', { name })}</Alert.Title>
          <Alert.Description className="dialog-desc">
            {t(locale, canSuspend ? 'vmCloseDesc' : 'vmCloseDescNoSuspend')}
          </Alert.Description>
        </div>
        <div className="dialog-foot">
          <Button disabled={busy} onClick={onStop}>{t(locale, 'stop')}</Button>
          <Button variant="primary" disabled={busy || !canSuspend} onClick={onSuspend}>{t(locale, 'suspend')}</Button>
          <Alert.Cancel asChild><Button>{t(locale, 'cancel')}</Button></Alert.Cancel>
        </div>
      </Alert.Content>
    </Alert.Portal>
  </Alert.Root>
)
