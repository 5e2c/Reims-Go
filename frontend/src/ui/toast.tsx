import * as RToast from '@radix-ui/react-toast'
import { CircleCheck, CircleX, X } from 'lucide-react'
import React, { useCallback, useState } from 'react'
import { IconButton } from './controls'

export interface ToastInput {
  kind: 'ok' | 'error'
  title: string
  description?: string
  action?: { label: string; onClick: () => void }
}

export interface ToastItem extends ToastInput {
  id: number
}

let seq = 1

export function useToasts() {
  const [items, setItems] = useState<ToastItem[]>([])
  const push = useCallback((input: ToastInput) => {
    setItems((prev) => [...prev.slice(-3), { ...input, id: seq++ }])
  }, [])
  const remove = useCallback((id: number) => setItems((prev) => prev.filter((i) => i.id !== id)), [])
  return { items, push, remove }
}

interface ToasterProps {
  items: ToastItem[]
  onRemove: (id: number) => void
  closeLabel: string
}

export const Toaster: React.FC<ToasterProps> = ({ items, onRemove, closeLabel }) => (
  <RToast.Provider swipeDirection="right">
    {items.map((item) => (
      <RToast.Root
        key={item.id}
        className={`toast ${item.kind}`}
        duration={item.kind === 'error' ? 8000 : 3000}
        onOpenChange={(open) => { if (!open) onRemove(item.id) }}
      >
        {item.kind === 'ok' ? <CircleCheck size={16} /> : <CircleX size={16} />}
        <div className="toast-text">
          <RToast.Title className="toast-title">{item.title}</RToast.Title>
          {item.description && <RToast.Description className="toast-desc">{item.description}</RToast.Description>}
        </div>
        {item.action && (
          <RToast.Action asChild altText={item.action.label}>
            <button type="button" className="btn" onClick={item.action.onClick}>{item.action.label}</button>
          </RToast.Action>
        )}
        <RToast.Close asChild>
          <IconButton small label={closeLabel} icon={<X size={14} />} tipSide="top" />
        </RToast.Close>
      </RToast.Root>
    ))}
    <RToast.Viewport className="toast-viewport" />
  </RToast.Provider>
)
