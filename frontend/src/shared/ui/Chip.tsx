import { X } from 'lucide-react'
import { chipClass } from './classes'

export function Chip({ label, onRemove }: { label: string; onRemove: () => void }) {
  return (
    <button type="button" aria-label={`Remove ${label}`} onClick={onRemove} className={chipClass(true)}>
      {label}
      <X size={14} aria-hidden />
    </button>
  )
}
