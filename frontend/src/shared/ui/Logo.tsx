import { Link } from 'react-router'

// Wordmark: a pixel block standing in for the dot of the cloud.
// compact keeps only the mark below sm, where the navigation bar needs the room. to is the first page of
// whoever sees it.
export function Logo({
  className = '',
  compact = false,
  to = '/',
}: {
  className?: string
  compact?: boolean
  to?: string
}) {
  return (
    <Link
      data-pad-skip
      to={to}
      aria-label="PixelCloud home"
      className={`group -m-3 flex items-center gap-2.5 p-3 ${className}`}
    >
      <svg aria-hidden viewBox="0 0 20 20" className="size-6 shrink-0 overflow-visible">
        <rect x="0" y="8" width="8" height="8" fill="currentColor" />
        <rect
          x="8"
          y="4"
          width="8"
          height="8"
          fill="var(--color-ember)"
          className="transition-transform duration-[280ms] ease-out-expo group-hover:-translate-y-[2.5px] motion-reduce:transition-none motion-reduce:group-hover:translate-y-0"
        />
        <rect x="12" y="12" width="4" height="4" fill="currentColor" />
      </svg>
      <span className={`text-[18px] font-[780] tracking-[-0.045em] text-ink ${compact ? 'max-sm:sr-only' : ''}`}>
        PixelCloud
      </span>
    </Link>
  )
}
