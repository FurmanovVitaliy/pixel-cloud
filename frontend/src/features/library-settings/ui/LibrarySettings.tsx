import { Columns2, GalleryHorizontalEnd, LayoutGrid, SlidersHorizontal } from 'lucide-react'
import { useState } from 'react'
import { SORTS, storedSort, storeSort, type SortKey } from '@/entities/game'
import { usePreference } from '@/shared/lib/interfacePrefs'
import { Panel } from '@/shared/ui/Panel'
import { PixelArrow } from '@/shared/ui/PixelArrow'
import './settings.css'

const views = { Reel: GalleryHorizontalEnd, Grid: LayoutGrid, Split: Columns2 }

export function ViewPicker({ compact = false }: { compact?: boolean }) {
  const [view, set] = usePreference('view')
  return (
    <div role="group" aria-label="Library view" className={compact ? 'lib-views library-choice' : 'library-choice'}>
      {Object.entries(views).map(([label, Icon]) => (
        <button
          key={label}
          type="button"
          aria-pressed={view === label}
          title={label}
          aria-label={label}
          onClick={() => set(label)}
        >
          <Icon aria-hidden size={17} />
          <span className={compact ? 'max-xl:hidden' : undefined}>{label}</span>
        </button>
      ))}
    </div>
  )
}

function Options({ label, name, items }: { label: string; name: 'density' | 'grid' | 'light'; items: string[] }) {
  const [value, set] = usePreference(name)
  return (
    <fieldset>
      <legend>{label}</legend>
      <div className="library-choice">
        {items.map((item) => (
          <button key={item} type="button" aria-pressed={value === item} onClick={() => set(item)}>
            {item}
          </button>
        ))}
      </div>
    </fieldset>
  )
}

export function LibrarySettings({ sort, onSort }: { sort?: SortKey; onSort?: (key: SortKey) => void }) {
  const [order, setOrder] = useState(() => storedSort() ?? 'name')
  const title = 'Customize library'
  return (
    <Panel
      title={title}
      className={onSort ? 'lib-tool lib-icon' : 'account-row'}
      trigger={
        <>
          <SlidersHorizontal size={19} aria-hidden className="text-muted" />
          {onSort ? (
            <span className="sr-only">{title}</span>
          ) : (
            <>
              <span className="flex-1">{title}</span>
              <span className="rotate-180 text-faint">
                <PixelArrow back />
              </span>
            </>
          )}
        </>
      }
    >
      {(close) => (
        <div className="library-settings">
          <fieldset>
            <legend>Library view</legend>
            <ViewPicker />
          </fieldset>
          <Options name="density" label="Grid density" items={['Compact', 'Balanced', 'Large']} />
          <Options name="light" label="Ambient light" items={['Off', 'Soft', 'Vivid']} />
          <Options name="grid" label="Background grid" items={['Reactive', 'Calm', 'Off']} />
          <fieldset>
            <legend>Sort by</legend>
            <div className="library-choice">
              {SORTS.map(({ key, label }) => (
                <button
                  key={key}
                  type="button"
                  aria-pressed={(sort ?? order) === key}
                  onClick={() => {
                    if (onSort) onSort(key)
                    else {
                      storeSort(key)
                      setOrder(key)
                    }
                  }}
                >
                  {label}
                </button>
              ))}
            </div>
          </fieldset>
          <button type="button" className="auth-submit" onClick={close}>
            Done <PixelArrow compact />
          </button>
        </div>
      )}
    </Panel>
  )
}
