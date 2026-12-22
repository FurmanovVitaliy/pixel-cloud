import { Link } from 'react-router'
import { PixelArrow } from '@/shared/ui/PixelArrow'
import { PLAY_ASK, type ResumeTarget } from '../model/useShellNav'

export function ResumePill({ target, variant }: { target: ResumeTarget; variant: 'bar' | 'float' | 'float-top' }) {
  const label = target.name ? `Resume ${target.name}` : 'Resume game'
  const layout =
    variant === 'bar' ? 'shrink-0' : variant === 'float-top' ? 'site-resume-float site-resume-top' : 'site-resume-float'
  return (
    <Link
      to={`/session/${target.gameId}`}
      state={PLAY_ASK}
      aria-label={label}
      className={`site-action tap-44 ${layout}`}
    >
      <span aria-hidden className={`size-[5px] shrink-0 bg-ground ${target.connected ? '' : 'opacity-65'}`} />
      <span className="truncate">
        Resume
        {target.name && (
          <span className={variant === 'bar' ? 'max-lg:hidden' : ''}>
            {' · '}
            <span className="inline-block max-w-[14ch] truncate align-bottom">{target.name}</span>
          </span>
        )}
      </span>
      <PixelArrow compact />
    </Link>
  )
}
