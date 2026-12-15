import { X } from 'lucide-react'

// Chip: a filter in force, with its own way out. The cross has a finger-sized target around it.
export function Chip({ label, onRemove }: { label: string; onRemove: () => void }) {
  return (
    <span className="inline-flex h-8 animate-[fade-in_var(--dur-2)_ease-out] items-center gap-1 rounded-full border border-ember/50 bg-ember/10 pr-1 pl-3 text-[13px] font-semibold motion-reduce:animate-none">
      {label}
      <button
        type="button"
        aria-label={`Remove ${label}`}
        onClick={onRemove}
        className="press relative grid size-6 place-items-center rounded-full text-ink/70 transition-[background-color,color,transform] duration-(--dur-2) before:absolute before:-inset-2.5 hover:bg-white/10 hover:text-ink active:bg-white/10"
      >
        <X className="size-3.5" aria-hidden />
      </button>
    </span>
  )
}
