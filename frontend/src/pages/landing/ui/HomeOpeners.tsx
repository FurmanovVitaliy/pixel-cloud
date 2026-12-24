import { NotebookPen, Trophy } from 'lucide-react'
import type { ReactNode } from 'react'
import type { useAchievements } from '@/entities/game'
import { shelfOf, useJournal } from '@/entities/journal'
import { Panel } from '@/shared/ui/Panel'
import { useLast } from '../model/useLast'
import { AllAchievements, Progress, Running } from './AllAchievements'
import { Swap } from '@/shared/ui/Swap'

// Where the journal and the achievements have no place on the page, they open over it: from two tiles
// under the buttons, or from two words beside the label on a low screen. One markup for both: the
// styles choose, and a turn of the phone does not close what is open.
export function HomeOpeners({
  gameId,
  gameName,
  username,
  achievements,
  journal,
}: {
  gameId: string
  gameName: string
  username: string
  achievements: ReturnType<typeof useAchievements>
  journal: ReactNode
}) {
  const { entries, ready } = useJournal(shelfOf(username, gameId))
  const left = entries.find((e) => e.kind === 'left')?.text?.trim()
  const told = achievements.data?.total ? achievements.data : undefined
  const last = useLast(told)
  // While Steam is asked about the next game the tile keeps its place.
  const data = told ?? (achievements.isLoading ? last : undefined)
  return (
    <div className="home-openers">
      {data && (
        <span className="ach-told" data-asking={!told || undefined} inert={!told}>
          <AllAchievements
            gameName={gameName}
            query={achievements}
            data={data}
            className="home-open"
            trigger={
              <>
                <Trophy aria-hidden />
                <b className="home-open-more">Achievements</b>
                <span className="tabular">
                  <Running values={[data.unlocked ?? 0, data.total]} />
                </span>
                <Progress data={data} />
              </>
            }
          />
        </span>
      )}
      <Panel
        title="Journal"
        label="Open the journal"
        className="home-open"
        trigger={
          <>
            <NotebookPen aria-hidden />
            <b>Journal</b>
            <span className="home-open-more swaps">
              <Swap as="span" id={ready ? gameId : undefined}>
                {left || 'Write where you stopped'}
              </Swap>
            </span>
          </>
        }
      >
        {journal}
      </Panel>
    </div>
  )
}
