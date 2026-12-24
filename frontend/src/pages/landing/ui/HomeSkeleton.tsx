import { hasBlocks, type StageLayout } from '@/shared/lib/stageLayout'
import { shelfSize } from '../model/shelfSize'

// The places of the page while the games load: the same grid, so nothing moves when they arrive.
export function HomeSkeleton({ layout }: { layout: StageLayout }) {
  return (
    <div className="home-grid" aria-busy="true" aria-label="Loading home">
      <div className="home-eyebrow">
        <span className="skeleton home-bone" />
      </div>
      <div className="game-mark">
        <span className="skeleton home-bone" />
      </div>
      <div className="home-meta">
        <span className="skeleton home-bone" />
      </div>
      <div className="game-scale">
        <span className="skeleton home-bone" />
      </div>
      <div className="home-actions">
        <span className="skeleton home-play-bone" />
        <span className="skeleton stage-pin" />
      </div>
      <div className="home-shelf">
        <div className="home-shelf-head">
          <span className="skeleton home-bone" />
        </div>
        <div className="home-covers">
          {Array.from({ length: shelfSize(layout) }, (_, i) => (
            <span key={i} className="home-cover-art skeleton" />
          ))}
        </div>
      </div>
      {hasBlocks(layout) && (
        <div className="home-right" aria-hidden>
          <div className="glass home-card-bone" />
          <div className="glass home-card-bone" />
        </div>
      )}
    </div>
  )
}
