import { useQueryClient } from '@tanstack/react-query'
import { useCallback, useEffect, useRef, useState } from 'react'
import { useLocation, useNavigate } from 'react-router'
import { shelfOf } from '@/entities/journal'
import { useMe } from '@/entities/viewer'
import {
  GameCursor,
  StreamHud,
  demoSessionStore,
  firstStatsLevel,
  isPlayAsk,
  largeScreen,
  loadFrameRate,
  loadResolution,
  micAsked,
  nextFrameRate,
  nextResolution,
  nextStatsLevel,
  saveFrameRate,
  saveResolution,
  screenPixels,
  useChrome,
  useMicrophone,
  usePlaySession,
  useStreamStatus,
  type FrameRate,
  type Resolution,
} from '@/features/play'
import { LayoutEditor, TouchGamepad, useTouchGamepad, useTouchProfile } from '@/features/touch-gamepad'
import { demoApi } from '@/shared/api/demo'
import { STATS_FOR_ALL } from '@/shared/config'
import { hasBlocks, useStageLayout } from '@/shared/lib/stageLayout'
import { onTvApp } from '@/shared/lib/tvApp'
import { usePresence } from '@/shared/lib/usePresence'
import { Swap } from '@/shared/ui/Swap'
import { useSessionClock } from '../model/clock'
import { sessionView, stepsOf, type Ending, type Gate } from '../model/sessionView'
import { useDemoCountdown } from '../model/useDemoCountdown'
import { canFullscreen, toggleFullscreen, useFullscreen } from '../model/useFullscreen'
import { useKeyboardMouse } from '../model/useKeyboardMouse'
import { useMenuKeys } from '../model/useMenuKeys'
import { usePlayedGame } from '../model/usePlayedGame'
import { useMenuPad, useSessionMenu } from '../model/useSessionMenu'
import { useSessionShots } from '../model/useSessionShots'
import { useTapToPlay } from '../model/useTapToPlay'
import { PadNotice, TrustNotice } from './Notices'
import { PlayBack } from './PlayBack'
import { PlayChrome } from './PlayChrome'
import { PlayMenu } from './PlayMenu'
import { SessionStage } from './SessionStage'
import { TextPanel } from './TextPanel'
import '@/shared/ui/stage.css'
import './play.css'

// How long the picture behind the screens stays under the game that comes in over it, and the menu
// takes to go (play.css, playMenu.css).
const BACK_OUT_MS = 900
const MENU_OUT_MS = 200

// PlayScreen is the stream of one game with everything over it: the screens of the session's steps, the
// menu, the stream's numbers and the notices. gate: the player's saved games are not open yet.
export function PlayScreen({
  gameId,
  gate,
  saves,
  demo = false,
}: {
  gameId: string
  gate: Gate | null
  saves: boolean
  demo?: boolean
}) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [attempt, setAttempt] = useState(0)
  // The game starts anew only when a button of the site asked for it; the mark is taken off the
  // history entry, so a reload or a restored tab does not start it again.
  const { pathname, state: entry } = useLocation()
  const [asked] = useState(() => isPlayAsk(entry))
  useEffect(() => {
    if (isPlayAsk(entry)) navigate(pathname, { replace: true, state: null })
  }, [entry, pathname, navigate])
  const [frameRate, setFrameRate] = useState<FrameRate>(loadFrameRate)
  const [resolution, setResolution] = useState<Resolution>(loadResolution)
  const [bigScreen] = useState(() => largeScreen(...screenPixels()))
  const video = useRef<HTMLVideoElement>(null)
  // The stats and the measuring they send to the station are everyone's unless STATS_FOR_ALL is
  // off; then a player without the admin role neither sees them nor sends anything of the kind.
  const me = useMe().user
  const statsAllowed = STATS_FOR_ALL || me?.role === 'ADMIN'
  const [statsAsked, setStats] = useState(() => firstStatsLevel(location.search))
  const stats = statsAllowed ? statsAsked : 'off'
  const nextStats = useCallback(() => setStats(nextStatsLevel), [])
  const menu = useSessionMenu()
  const { open: menuOpen, setOpen: setMenuOpen } = menu
  const session = usePlaySession(
    gameId,
    attempt,
    frameRate,
    video,
    stats !== 'off',
    menu.handoff,
    asked || attempt > 0,
    demo,
    !gate,
  )
  const { state, stream, peer, pad, trust, start, streamStatus } = session
  const streaming = state.phase === 'streaming'
  const running = streaming && start === 'running'
  const { ran, played } = useSessionClock(running, attempt)
  const { tapToPlay, playByTap } = useTapToPlay(video, state.phase, stream)
  const [ending, setEnding] = useState<Ending>(null)
  const [declined, setDeclined] = useState(false)

  const view = sessionView({ ...session, gate, tapToPlay, demo, saves, ran, ending, declined })
  // The game alone is on the screen; the menu and the panels may stand over it.
  const inGame = view === null
  useMenuPad(menu, !inGame)
  useSessionShots(video, running && !demo, me ? shelfOf(me.username, gameId) : null)
  const demoLeftMs = useDemoCountdown(demo, state.phase)
  const { game, picture } = usePlayedGame(gameId, demo)
  const { stage, layout } = useStageLayout()

  const leaveSession = () => {
    if (demo) {
      const stored = demoSessionStore.load()
      demoSessionStore.clear()
      if (stored?.sessionId && stored.demoToken) {
        void demoApi.endPlay(stored.sessionId, stored.demoToken).catch(() => {})
      }
      navigate(`/demo/game/${gameId}`)
      return
    }
    navigate(`/game/${gameId}`)
  }
  const endSession = () => {
    setMenuOpen(false)
    setEnding('asked')
    session.endSession().then(
      () => {
        setEnding('done')
        queryClient.setQueryData(['currentPlay'], null)
        void queryClient.invalidateQueries({ queryKey: ['stats'] })
      },
      () => setEnding('stuck'),
    )
  }
  const restart = () => {
    setEnding(null)
    setDeclined(false)
    setAttempt((n) => n + 1)
  }
  const toggleFrameRate = () => {
    const next = nextFrameRate(frameRate)
    saveFrameRate(next)
    setFrameRate(next)
  }
  // The resolution is the session's from its start: the choice takes the next game (resolution.ts).
  const toggleResolution = () => {
    const next = nextResolution(resolution)
    saveResolution(next)
    setResolution(next)
  }
  const [typing, setTyping] = useState(false)
  // The controls fade out while playing and come back on a move of the mouse or a touch.
  const chrome = useChrome(inGame)
  const fullscreen = useFullscreen()

  useEffect(() => {
    if (video.current && video.current.srcObject !== stream) video.current.srcObject = stream
  }, [stream])

  // An expired login shows its own screen; the site forgets the player as they leave it, so either
  // way on goes through the login.
  useEffect(() => {
    if (state.phase !== 'ended' || state.reason !== 'login') return
    return () => {
      queryClient.setQueryData(['me'], null)
    }
  }, [state, queryClient])

  // The TV app has no keyboard, keeps 30 fps and is always full screen.
  const tv = onTvApp()
  // A screen with a mouse has a keyboard: its keys go to the game, the text panel is for the rest.
  const [keyboard] = useState(() => !tv && window.matchMedia?.('(pointer: fine)').matches === true)
  // The touch gamepad's layout editor, over the game while it streams.
  const [editingTouch, setEditingTouch] = useState(false)
  const typingNow = typing && inGame
  const panel = typingNow || editingTouch
  const touch = useTouchGamepad({ tv, pad, streaming, running, covered: !inGame || panel || menuOpen })
  const touchProfile = useTouchProfile(!demo && !!me)
  // The keys and the mouse are the game's while it streams and no panel is open over it.
  const keysToGame = useKeyboardMouse({
    video,
    tv,
    send: session.sendInput,
    active: inGame && !panel && !menuOpen && !tv,
    typing: typingNow,
    menu: menuOpen,
  })
  useMenuKeys(inGame && !editingTouch, menu.toggle, statsAllowed ? nextStats : undefined)
  // The microphone, while it is tried out by ?mic=1 (features/play/input/microphone.ts).
  const [micOffered] = useState(() => !tv && micAsked(location.search))
  const mic = useMicrophone(peer)

  const menuShown = usePresence(menuOpen && inGame, MENU_OUT_MS)
  const back = usePresence(!inGame, BACK_OUT_MS)
  const streamNow = useStreamStatus(streamStatus, menuShown.mounted)
  // Outside the menu and the panels the controls come and go with the player's hand.
  const controls = inGame && !panel && !menuOpen && chrome
  const steps = stepsOf(saves)
  const screenful = !tv && canFullscreen() ? { on: fullscreen, toggle: toggleFullscreen } : undefined

  return (
    <div className="play" data-idle={(inGame && !controls && !panel && !menuOpen) || undefined}>
      {back.mounted && (
        <PlayBack
          picture={picture}
          lit={view?.step ? (steps.indexOf(view.step) + 1) / steps.length : view?.kind === 'ended' ? 0.3 : 0.6}
          leaving={back.leaving}
        />
      )}
      <video
        ref={video}
        autoPlay
        playsInline
        className="play-video"
        data-on={(ran && view?.kind !== 'ended' && view?.kind !== 'tap') || undefined}
      />
      {!tv && (
        <GameCursor
          cursor={session.cursor}
          video={video}
          visible={() => keysToGame.current && document.pointerLockElement === video.current}
        />
      )}
      {touch.on && <TouchGamepad layout={touchProfile.layout} />}

      <div ref={stage} className="play-over stage" data-layout={layout}>
        <Swap id={view ? 'around' : undefined} className="play-cover">
          {view && (
            <SessionStage
              {...session}
              view={view}
              gameId={gameId}
              game={game}
              account={me?.email ?? ''}
              demo={demo}
              saves={saves}
              played={played}
              roomy={hasBlocks(layout)}
              onLeave={leaveSession}
              onRestart={restart}
              onTap={playByTap}
              onDecline={() => setDeclined(true)}
              onEnd={endSession}
              onKeep={() => setEnding(null)}
            />
          )}
        </Swap>

        {inGame && (
          <PlayChrome
            shown={controls}
            onMenu={() => setMenuOpen(true)}
            fullscreen={screenful}
            realPad={touch.realPad}
            demoLeftMs={demoLeftMs}
          />
        )}
        {inGame && (
          <div className="play-hud">
            <StreamHud
              level={stats}
              stream={streamStatus}
              input={session.inputStatus}
              shortcut={keyboard ? 'Ctrl H' : undefined}
              onClose={controls ? () => setStats('off') : undefined}
            />
          </div>
        )}
        {inGame && !menuOpen && !typingNow && trust && !trust.ok && (
          <TrustNotice key={trust.reason} reason={trust.reason} controls={controls} />
        )}
        {controls && !pad && <PadNotice />}

        {typingNow && (
          <TextPanel
            onSend={(text) => {
              const sent = session.sendText(text)
              if (sent) setTyping(false)
              return sent
            }}
            onClose={() => setTyping(false)}
          />
        )}

        {menuShown.mounted && (
          <PlayMenu
            game={game}
            leaving={menuShown.leaving}
            played={played}
            saves={saves}
            demoLeftMs={demo ? demoLeftMs : null}
            controls={{
              stats: statsAllowed ? { level: stats, next: nextStats } : undefined,
              fullscreen: screenful,
              frameRate: tv ? undefined : { value: frameRate, next: toggleFrameRate },
              resolution: !tv && bigScreen ? { value: resolution, next: toggleResolution } : undefined,
              type:
                tv || keyboard
                  ? undefined
                  : () => {
                      setMenuOpen(false)
                      setTyping(true)
                    },
              mic: micOffered ? mic : undefined,
              touch: touch.offered
                ? {
                    shown: touch.shown,
                    toggle: touch.toggle,
                    edit: () => {
                      setMenuOpen(false)
                      setEditingTouch(true)
                    },
                  }
                : undefined,
            }}
            facts={{
              pad,
              touch: !touch.realPad && touch.offered && touch.shown,
              keyboard,
              tv,
              statsKey: statsAllowed,
              trusted: trust?.ok,
              status: streamNow,
            }}
            onResume={() => setMenuOpen(false)}
            onLeave={leaveSession}
            onEnd={demo ? undefined : endSession}
          />
        )}
      </div>

      {editingTouch && touch.offered && inGame && (
        <LayoutEditor
          profile={touchProfile.profile}
          onSave={(next) => {
            touchProfile.save(next)
            setEditingTouch(false)
          }}
          onCancel={() => setEditingTouch(false)}
        />
      )}
    </div>
  )
}
