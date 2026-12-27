import { Lock } from 'lucide-react'
import { rarityOf } from '@/entities/game'
import type { SteamAchievement } from '@/shared/api/types'

function dateOf(seconds: number) {
  const at = new Date(seconds * 1000)
  const day = at.toLocaleDateString([], { month: 'short', day: 'numeric', year: 'numeric' })
  return day + ' · ' + at.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })
}

export function AchievementRow({ item }: { item: SteamAchievement }) {
  const icon = item.unlocked ? item.icon : item.iconLocked || item.icon
  const rarity = item.rarity === undefined ? null : rarityOf(item.rarity)
  return (
    <li className="ach-row">
      <span className="ach-icon">
        {icon && <img src={icon} alt="" loading="lazy" />}
        {!item.unlocked && (
          <i>
            <Lock aria-label="Locked" />
          </i>
        )}
      </span>
      <div className="ach-words">
        <b title={item.name}>{item.name}</b>
        <p title={item.description}>{item.description || (item.unlocked ? '' : 'Hidden until you unlock it')}</p>
      </div>
      <div className="ach-side tabular">
        {rarity && (
          <span data-rarity={rarity}>
            <em>{item.rarity!.toFixed(1)}%</em> {rarity}
          </span>
        )}
        {!!item.unlocked && !!item.unlockedAt && <time>{dateOf(item.unlockedAt)}</time>}
      </div>
    </li>
  )
}
