import { useMutation, useQueryClient } from '@tanstack/react-query'
import { ExternalLink, Link2, RefreshCw } from 'lucide-react'
import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { gamesApi } from '@/shared/api/games'
import type { Catalog, SteamLibrary } from '@/shared/api/types'
import { ago, refreshedAt } from '@/entities/game'
import { useSteamLink } from '../model/useSteamLink'

// Where a player opens the games of their Steam profile to the hub.
export const STEAM_PRIVACY_URL = 'https://steamcommunity.com/my/edit/settings'

// PrivacyLink leads to what the site keeps of the player's Steam data.
export function PrivacyLink({ short = false }: { short?: boolean }) {
  return (
    <Link
      to="/details#legal"
      title={short ? 'How we keep Steam data' : undefined}
      className="hit-area text-[13px] whitespace-nowrap text-faint underline-offset-4 transition-colors duration-(--dur-2) ease-out-expo hover:text-ink hover:underline"
    >
      {short ? 'Privacy' : 'How we keep Steam data'}
    </Link>
  )
}

// SteamBar tells the player of the steam mode where their Steam games stand: not linked, a
// hidden profile, Steam silent, or when the list was last asked for.
export function SteamBar({ steam }: { steam?: SteamLibrary }) {
  const queryClient = useQueryClient()
  const link = useSteamLink()
  const refresh = useMutation({
    mutationFn: gamesApi.refreshSteam,
    onSuccess: (lib) => queryClient.setQueryData<Catalog>(['catalog'], (c) => (c ? { ...c, steam: lib } : c)),
  })
  const refreshButton = (label: string) => (
    <button className="lib-tool" disabled={refresh.isPending} onClick={() => refresh.mutate()}>
      <RefreshCw className={`size-3.5 ${refresh.isPending ? 'animate-spin' : ''}`} aria-hidden /> {label}
    </button>
  )

  if (!steam?.linked) {
    return (
      <Notice text="Only play on trusted stations. The station holds your Steam sign-in during play.">
        <button type="button" className="lib-tool" disabled={link.isPending} onClick={() => link.mutate()}>
          <Link2 className="size-4" aria-hidden /> Link Steam
        </button>
        <PrivacyLink short />
      </Notice>
    )
  }
  if (steam.unavailable) {
    return (
      <Notice text="Steam did not tell us your games. Steam will check when you play.">
        {refreshButton('Try again')}
      </Notice>
    )
  }
  if (!steam.visible) {
    return (
      <Notice text="Your Steam profile hides your games. Set “Game details” to Public.">
        <a href={STEAM_PRIVACY_URL} target="_blank" rel="noreferrer" className="lib-tool">
          Privacy <ExternalLink className="size-3.5" aria-hidden />
        </a>
        {refreshButton('Check again')}
      </Notice>
    )
  }
  const when = refreshedAt(steam)
  return (
    // One quiet line short enough to stay one line on a phone: what it is, and a text action to
    // renew it; no frame beside the tabs. On a phone it spans the screen under the tabs.
    <p className="flex items-center justify-end gap-x-3 text-[13px] whitespace-nowrap text-muted compact:justify-between">
      <span title="Your Steam library">Steam{when && <> · {ago(when)}</>}</span>
      <button
        type="button"
        disabled={refresh.isPending}
        onClick={() => refresh.mutate()}
        className="tap-44 relative inline-flex h-9 items-center gap-1.5 font-semibold text-ink/85 transition-colors duration-(--dur-2) ease-out-expo hover:text-ink active:text-ink disabled:opacity-45"
      >
        <RefreshCw className={`size-3.5 ${refresh.isPending ? 'animate-spin' : ''}`} aria-hidden /> Refresh
      </button>
      <span aria-hidden className="text-faint compact:hidden">
        ·
      </span>
      <PrivacyLink short />
    </p>
  )
}

// Keep the actions within reach even on a landscape phone.
function Notice({ text, children }: { text: string; children: ReactNode }) {
  return (
    <div className="flex flex-wrap items-center gap-2 text-sm text-muted">
      <p className="min-w-0 flex-1 dock:basis-full">{text}</p>
      <div className="flex items-center gap-3">{children}</div>
    </div>
  )
}
