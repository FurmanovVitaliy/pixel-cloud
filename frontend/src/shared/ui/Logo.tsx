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
      className={`-m-3 flex items-center gap-2.5 p-3 ${className}`}
    >
      <img src="/logo.svg" alt="" className="size-6 shrink-0" />
      <span className={`text-[18px] font-[780] tracking-[-0.045em] text-ink ${compact ? 'max-sm:sr-only' : ''}`}>
        PIXELCLOUD
      </span>
    </Link>
  )
}
