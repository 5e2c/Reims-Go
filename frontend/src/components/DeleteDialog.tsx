import * as Alert from '@radix-ui/react-alert-dialog'
import React, { useState } from 'react'
import { t } from '../i18n'
import { Locale } from '../types'

interface Props {
  locale: Locale
  name: string
  onCancel: () => void
  onConfirm: (keepFiles: boolean) => void
}

export const DeleteDialog: React.FC<Props> = ({ locale, name, onCancel, onConfirm }) => {
  const [keepFiles, setKeepFiles] = useState(false)
  return (
    <Alert.Root open onOpenChange={(open) => { if (!open) onCancel() }}>
      <Alert.Portal>
        <Alert.Overlay className="overlay" />
        <Alert.Content className="dialog sm">
          <div className="dialog-body">
            <Alert.Title className="dialog-title">{t(locale, 'deleteTitle', { name })}</Alert.Title>
            <Alert.Description className="dialog-desc">
              {t(locale, keepFiles ? 'deleteDescKeep' : 'deleteDesc')}
            </Alert.Description>
            <label className="choice">
              <input type="checkbox" checked={keepFiles} onChange={(e) => setKeepFiles(e.target.checked)} />
              {t(locale, 'deleteKeepFiles')}
            </label>
          </div>
          <div className="dialog-foot">
            <Alert.Cancel asChild>
              <button type="button" className="btn">{t(locale, 'cancel')}</button>
            </Alert.Cancel>
            <Alert.Action asChild>
              <button type="button" className="btn btn-danger" onClick={() => onConfirm(keepFiles)}>
                {t(locale, 'deleteConfirm')}
              </button>
            </Alert.Action>
          </div>
        </Alert.Content>
      </Alert.Portal>
    </Alert.Root>
  )
}
