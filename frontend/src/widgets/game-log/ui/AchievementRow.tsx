import { Lock } from 'lucide-react'
import { rarityOf } from '@/entities/game'
import type { SteamAchievement } from '@/shared/api/types'

function dateOf(seconds: number, full: boolean) {
  const at = new Date(seconds * 1000)
  const year = full || at.getFullYear() !== new Date().getFullYear() ? 'numeric' : undefined
  const day = at.toLocaleDateString([], { month: 'short', day: 'numeric', year })
  return full ? day + ' · ' + at.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' }) : day
}

// One achievement: short in the block on Home, full in the list of all.
export function AchievementRow({ item, full = false }: { item: SteamAchievement; full?: boolean }) {
  const icon = item.unlocked ? item.icon : item.iconLocked || item.icon
  const rarity = item.rarity === undefined ? null : rarityOf(item.rarity)
  return (
    <li className="ach-row" data-full={full || undefined}>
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
            <em>{item.rarity!.toFixed(1)}%</em>
            {full && ' ' + rarity}
          </span>
        )}
        {!!item.unlocked && !!item.unlockedAt && <time>{dateOf(item.unlockedAt, full)}</time>}
      </div>
    </li>
  )
}
