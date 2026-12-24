import type { CSSProperties } from 'react'
import { FadeImage } from '@/shared/ui/FadeImage'
import { ReticleGrid } from '@/shared/ui/ReticleGrid'

// Behind the screens around the game: its banner across the whole screen, the hero beside the words.
// lit, from 0 to 1, is how far the start has come: the picture brightens with it.
export function PlayBack({
  picture,
  lit,
  leaving,
}: {
  picture?: { url: string; focus?: number }
  lit: number
  leaving: boolean
}) {
  return (
    <div
      className="play-back"
      data-leaving={leaving || undefined}
      style={{ '--lit': lit } as CSSProperties}
      aria-hidden
    >
      <ReticleGrid className="play-back-grid" />
      {picture && (
        <div className="play-picture" data-banner={picture.focus !== undefined || undefined}>
          <div>
            <FadeImage cors={picture.focus !== undefined} src={picture.url} focus={picture.focus} />
          </div>
        </div>
      )}
    </div>
  )
}
