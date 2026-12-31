import { ChevronRight, NotebookPen, Trophy } from 'lucide-react'
import { useRef, type ReactNode } from 'react'
import type { useAchievements } from '@/entities/game'
import { shelfOf, useJournal } from '@/entities/journal'
import { usePad } from '@/shared/pad/bindings'
import { Panel } from '@/shared/ui/Panel'
import { Swap } from '@/shared/ui/Swap'
import { useLast } from '../model/useLast'
import { AllAchievements, Progress, Running } from './AllAchievements'
import './openers.css'

// Where the journal and the achievements have no place on the page, they open over it: from two tiles,
// from two words on a low screen, or from the rows of a frame. One markup for all: the look is the
// styles' alone, and a turn of the phone does not close what is open.
export function Openers({
  look,
  gameId,
  gameName,
  username,
  achievements,
  none,
  journal,
}: {
  look: 'tiles' | 'words' | 'rows'
  gameId: string
  gameName: string
  username: string
  achievements: ReturnType<typeof useAchievements>
  // Said in the place of the achievements when Steam told none; without it the place is not there.
  none?: string
  journal: ReactNode
}) {
  const { entries, ready } = useJournal(shelfOf(username, gameId))
  const left = entries.find((e) => e.kind === 'left')?.text?.trim()
  const told = achievements.data?.total ? achievements.data : undefined
  const last = useLast(told)
  // While Steam is asked about the next game the tile keeps its place.
  const data = told ?? (achievements.isLoading ? last : undefined)
  const root = useRef<HTMLDivElement>(null)
  const press = (opener: string) => () => root.current?.querySelector<HTMLElement>(opener)?.click()
  usePad(
    root,
    { x: told && press('.ach-told > button'), y: press(':scope > button') },
    { hints: { x: 'Achievements', y: 'Journal' } },
  )
  return (
    <div ref={root} className="openers" data-look={look}>
      {data && (
        <span className="ach-told" data-asking={!told || undefined} inert={!told}>
          <AllAchievements
            gameName={gameName}
            query={achievements}
            data={data}
            className="opener"
            trigger={
              <>
                <Trophy aria-hidden />
                <b className="opener-more">Achievements</b>
                <span className="tabular">
                  <Running values={[data.unlocked ?? 0, data.total]} />
                </span>
                <Progress data={data} />
                <ChevronRight className="opener-go" aria-hidden />
              </>
            }
          />
        </span>
      )}
      {!data && none && (
        <div className="opener" data-none>
          <Trophy aria-hidden />
          <b className="opener-more">Achievements</b>
          <span>{achievements.isLoading ? 'Asking Steam…' : none}</span>
        </div>
      )}
      <Panel
        title="Journal"
        label="Open the journal"
        className="opener"
        padSkip
        trigger={
          <>
            <NotebookPen aria-hidden />
            <b>Journal</b>
            <span className="opener-more swaps">
              <Swap as="span" id={ready ? gameId : undefined}>
                {left || 'Write where you stopped'}
              </Swap>
            </span>
            <ChevronRight className="opener-go" aria-hidden />
          </>
        }
      >
        {journal}
      </Panel>
    </div>
  )
}
