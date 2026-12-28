import { Menu } from 'lucide-react'
import './hints.css'

export function PadHint({ label, className = '' }: { label: string; className?: string }) {
  const button = label === '← RS' ? 'rsLeft' : label === 'RS →' ? 'rsRight' : label.toLowerCase()
  const shape =
    label === 'LB' || label === 'RB'
      ? 'bumper'
      : label === 'LT' || label === 'RT'
        ? 'trigger'
        : label.length === 1
          ? 'face'
          : 'stick'
  return (
    <span aria-hidden className={`pad-hint ${className}`} data-pad-button={button} data-shape={shape}>
      {label === 'START' ? <Menu size={14} strokeWidth={2.6} /> : label}
    </span>
  )
}
