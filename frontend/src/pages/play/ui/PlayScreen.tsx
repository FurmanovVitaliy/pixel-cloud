import { useQueryClient } from '@tanstack/react-query'
import { ShieldAlert } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useLocation, useNavigate } from 'react-router'
import { shelfOf } from '@/entities/journal'
import { useMe } from '@/entities/viewer'
import {
  GameCursor,
  demoSessionStore,
  isPlayAsk,
  largeScreen,
  loadFrameRate,
  loadResolution,
  micAsked,
  nextFrameRate,
  nextResolution,
  saveFrameRate,
  saveResolution,
  screenPixels,
  statsAsked,
  Stats,
  useChrome,
  useMicrophone,
  usePlaySession,
  type FrameRate,
  type Resolution,
} from '@/features/play'
import { LayoutEditor, TouchGamepad, useTouchGamepad, useTouchProfile } from '@/features/touch-gamepad'
import { demoApi } from '@/shared/api/demo'
import { STATS_FOR_ALL } from '@/shared/config'
import { onTvApp } from '@/shared/lib/tvApp'
import { GamepadStatus } from '@/shared/pad/GamepadStatus'
import { useDemoCountdown } from '../model/useDemoCountdown'
import { toggleFullscreen, useFullscreen } from '../model/useFullscreen'
import { useKeyboardMouse } from '../model/useKeyboardMouse'
import { usePadMenu, usePadMenuPhase } from '../model/usePadMenu'
import { useSessionShots } from '../model/useSessionShots'
import { useTapToPlay } from '../model/useTapToPlay'
import { PhaseOverlay, StartOverlay, TapToPlayOverlay } from './SessionOverlays'
import { StreamBar } from './StreamBar'
import { TextPanel } from './TextPanel'

// How long a failed check of the home PC stays over the game before it waits for the controls.
const TRUST_WARNING_MS = 10_000

// PlayScreen is the stream of one game with everything over it: the controls, the panels and the
// screens of the session's steps.
export function PlayScreen({ gameId, demo = false }: { gameId: string; demo?: boolean }) {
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
  const admin = me?.role === 'ADMIN'
  const statsAllowed = STATS_FOR_ALL || admin
  const [statsOpen, setShowStats] = useState(() => statsAsked(location.search))
  const showStats = statsAllowed && statsOpen
  const padMenu = usePadMenu()
  const {
    state,
    stream,
    peer,
    pad,
    trust,
    start,
    older,
    untrusted,
    busy,
    saving,
    inputStatus,
    streamStatus,
    sendText,
    sendInput,
    cursor,
  } = usePlaySession(gameId, attempt, frameRate, video, showStats, padMenu.handoff, asked || attempt > 0, demo)
  const streaming = state.phase === 'streaming'
  useSessionShots(video, streaming && start === 'running' && !demo, me ? shelfOf(me.username, gameId) : null)
  const demoLeftMs = useDemoCountdown(demo, state.phase)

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
  // An ended session starts on Library: a pad's A then leaves rather than starting the game anew.
  const library = useRef<HTMLAnchorElement>(null)
  useEffect(() => {
    if (state.phase === 'ended') library.current?.focus({ preventScroll: true })
  }, [state.phase])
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
  const chrome = useChrome(streaming)
  const fullscreen = useFullscreen()
  // A failed check of the home PC shows over the game for a while, then with the controls.
  const [quietTrust, setQuietTrust] = useState<typeof trust>(null)
  const trustFresh = trust !== quietTrust

  useEffect(() => {
    if (!trust || trust.ok || state.phase !== 'streaming') return
    const timer = window.setTimeout(() => setQuietTrust(trust), TRUST_WARNING_MS)
    return () => window.clearTimeout(timer)
  }, [trust, state.phase])

  useEffect(() => {
    if (video.current && video.current.srcObject !== stream) video.current.srcObject = stream
  }, [stream])

  const { tapToPlay, playByTap } = useTapToPlay(video, state.phase, stream)
  const resume = usePadMenuPhase(padMenu, state.phase)

  // An expired login shows its own screen; the site forgets the player as they leave it, so either
  // way on goes through the login.
  useEffect(() => {
    if (state.phase !== 'ended' || state.reason !== 'login') return
    return () => {
      queryClient.setQueryData(['me'], null)
    }
  }, [state, queryClient])

  // Outside play, and while the player types or the pad is on them, the controls always show.
  const controls = chrome || typing || padMenu.open || !streaming
  // The TV app has no keyboard, keeps 30 fps and is always full screen.
  const tv = onTvApp()
  // A screen with a mouse has a keyboard: its keys go to the game, the text panel is for the rest.
  const [keyboard] = useState(() => !tv && window.matchMedia?.('(pointer: fine)').matches === true)
  // The touch gamepad's layout editor, over the game while it streams.
  const [editingTouch, setEditingTouch] = useState(false)
  const touch = useTouchGamepad({
    tv,
    pad,
    streaming,
    running: start === 'running',
    covered: typing || padMenu.open || editingTouch,
  })
  const touchProfile = useTouchProfile(!demo && !!me)
  // The keys and the mouse are the game's while it streams and no panel is open over it.
  const keysToGame = useKeyboardMouse({
    video,
    tv,
    send: sendInput,
    active: streaming && !typing && !padMenu.open && !tv,
    typing,
    menu: padMenu.open,
  })
  // The microphone, while it is tried out by ?mic=1 (features/play/input/microphone.ts).
  const [micOffered] = useState(() => !tv && micAsked(location.search))
  const mic = useMicrophone(peer)

  return (
    <div className={`absolute inset-0 bg-black ${controls ? '' : 'cursor-none'}`}>
      <video ref={video} autoPlay playsInline className="absolute inset-0 size-full object-contain" />
      {!tv && (
        <GameCursor
          cursor={cursor}
          video={video}
          visible={() => keysToGame.current && document.pointerLockElement === video.current}
        />
      )}

      <StreamBar
        shown={controls}
        streaming={streaming}
        tv={tv}
        onLeave={leaveSession}
        demoLeftMs={demo ? demoLeftMs : null}
        padMenu={padMenu.open}
        resume={resume}
        onResume={() => padMenu.setOpen(false)}
        realPad={touch.realPad}
        micOffered={micOffered}
        mic={mic}
        touch={touch}
        onEditTouch={() => setEditingTouch(true)}
        keyboard={keyboard}
        onType={() => setTyping((v) => !v)}
        frameRate={frameRate}
        onFrameRate={toggleFrameRate}
        bigScreen={bigScreen}
        resolution={resolution}
        onResolution={toggleResolution}
        statsAllowed={statsAllowed}
        showStats={showStats}
        onStats={() => setShowStats((v) => !v)}
        fullscreen={fullscreen}
        onFullscreen={toggleFullscreen}
      />

      {/* The home PC did not pass the owner's check: the game goes on, the player is told. */}
      {streaming && trust && !trust.ok && (controls || trustFresh) && (
        <div className="absolute inset-x-0 top-16 flex justify-center px-4">
          <div
            role="alert"
            className="flex max-w-[560px] items-start gap-2.5 rounded-2xl bg-black/80 px-4 py-2.5 text-sm text-ink backdrop-blur-md"
          >
            <ShieldAlert className="mt-0.5 size-4 shrink-0 text-ember" aria-hidden />
            <p>
              <span className="font-semibold">This server could not be verified</span>
              <span className="text-muted">
                {' '}
                — {trust.reason}. Your saved games stay off it: this game starts afresh. Do not enter passwords in it.
              </span>
            </p>
          </div>
        </div>
      )}

      {typing && streaming && (
        <TextPanel
          onSend={(text) => {
            const sent = sendText(text)
            if (sent) setTyping(false)
            return sent
          }}
          onClose={() => setTyping(false)}
        />
      )}

      {showStats && streaming && (
        // A phone on its side has less height than the lines: the panel scrolls rather than run off it.
        <div className="absolute top-16 right-4 max-h-[calc(100%-5rem)] overflow-y-auto rounded-xl">
          <Stats stream={streamStatus} input={inputStatus} />
        </div>
      )}

      {touch.on && <TouchGamepad layout={touchProfile.layout} />}

      {editingTouch && touch.offered && (
        <LayoutEditor
          profile={touchProfile.profile}
          onSave={(next) => {
            touchProfile.save(next)
            setEditingTouch(false)
          }}
          onCancel={() => setEditingTouch(false)}
        />
      )}

      {streaming && !pad && controls && (
        <div className="absolute inset-x-0 bottom-6 flex justify-center px-4">
          <div className="rounded-full bg-black/75 px-5 py-2.5 backdrop-blur-md">
            <GamepadStatus centered />
          </div>
        </div>
      )}

      {/* The station starts the game once it has the keys of the player's saved games. */}
      {streaming && start !== 'running' && (
        <StartOverlay untrusted={untrusted} older={older} saving={saving} start={start} demo={demo} />
      )}

      {streaming && start === 'running' && tapToPlay && <TapToPlayOverlay onTap={playByTap} />}

      {!streaming && (
        <PhaseOverlay
          state={state}
          busy={busy}
          saving={saving}
          gameId={gameId}
          demo={demo}
          library={library}
          onRestart={() => setAttempt((n) => n + 1)}
        />
      )}
    </div>
  )
}
