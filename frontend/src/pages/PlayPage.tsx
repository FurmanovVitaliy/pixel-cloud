import { useQueryClient } from '@tanstack/react-query'
import {
  Activity,
  ChevronLeft,
  Clock,
  Film,
  Gamepad2,
  Keyboard,
  Maximize,
  Mic,
  MicOff,
  Minimize,
  Monitor,
  ShieldAlert,
  SlidersHorizontal,
} from 'lucide-react'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Navigate, useLocation, useNavigate, useParams } from 'react-router'
import { demoApi } from '../api/demo'
import { useMe } from '../auth/useMe'
import { GamepadStatus } from '../components/GamepadStatus'
import { Button, ButtonLink, Field } from '../components/ui'
import { keysActions, usePlayerKeys } from '../keys/useKeys'
import { OpenSaves } from '../components/PlayerKeys'
import { suspendPadNavigation } from '../nav/padNavigation'
import { loadFrameRate, nextFrameRate, saveFrameRate, type FrameRate } from '../play/frameRate'
import {
  largeScreen,
  loadResolution,
  nextResolution,
  saveResolution,
  screenPixels,
  type Resolution,
} from '../play/resolution'
import { demoSessionStore, isPlayAsk, PLAY_ASK } from '../play/resume'
import type { EndReason } from '../play/session'
import { statsAsked } from '../play/ladder'
import { Stats } from '../play/Stats'
import { STATS_FOR_ALL } from '../config'
import { MAX_TEXT, textProblem } from '../play/text'
import { usePlaySession } from '../play/usePlaySession'
import { useChrome } from '../play/useChrome'
import { startKeyboardMouse } from '../play/keyboard'
import { GameCursor } from '../play/GameCursor'
import { micAsked, useMicrophone } from '../play/microphone'
import { PixelField } from '../components/PixelField'
import { PadHint } from '../nav/PadHint'
import { onTvApp } from '../tvApp'
import type { PadHandoff } from '../play/gamepad'
import { TouchGamepad } from '../play/touch/TouchGamepad'
import { useTouchGamepad } from '../play/touch/useTouchGamepad'
import { useTouchProfile } from '../play/touch/profile'
import { LayoutEditor } from '../play/touch/LayoutEditor'

// How long a failed check of the home PC stays over the game before it waits for the controls.
const TRUST_WARNING_MS = 10_000

const ENDED: Record<EndReason, { title: string; text: string }> = {
  restart: {
    title: 'The session has ended',
    text: 'The game was closed, the server dropped it, or you were away longer than 5 minutes.',
  },
  login: { title: 'Your login has expired', text: 'Log in again to come back to the game.' },
  blocked: { title: 'This account is blocked', text: 'Ask the owner of PixelCloud.' },
  error: { title: 'Something went wrong', text: '' },
}

// PlayPage starts the game once the player's saved games are open in this tab: the
// station gets their keys from here, and without them there is nothing it could open or seal.
export function PlayPage() {
  const { gameId = '' } = useParams()
  const { user } = useMe()
  const keys = usePlayerKeys(user?.email ?? '')

  // Locked keys the player chose to play without: a clean profile.
  if (keys.status === 'open' || (keys.status === 'locked' && keys.withoutSaves)) return <PlayScreen gameId={gameId} />

  return (
    <div className="absolute inset-0 bg-black">
      <Overlay>
        {keys.status === 'loading' ? (
          <>
            <Spinning />
            <h1 className="mt-7 text-[24px] font-bold tracking-[-0.01em]">Opening your saved games</h1>
          </>
        ) : keys.status === 'locked' ? (
          <div className="w-full">
            <OpenSaves account={user?.email ?? ''} onWithoutSaves={keysActions.playWithoutSaves} />
            <div className="mt-3 flex justify-center">
              <ButtonLink to={`/game/${gameId}`} variant="ghost">
                Back
              </ButtonLink>
            </div>
          </div>
        ) : (
          <>
            <h1 className="text-[28px] font-bold tracking-[-0.02em]">
              {keys.status === 'none' ? 'Your saved games are not set up' : 'Your saved games did not open'}
            </h1>
            <p className="mt-3 text-[15px] leading-relaxed text-muted">
              {keys.status === 'none'
                ? 'Log out and log in again with your password: that sets them up. Then come back to play.'
                : keys.error}
            </p>
            <div className="mt-8 flex flex-wrap justify-center gap-3">
              <ButtonLink to="/account">Account</ButtonLink>
              <ButtonLink to="/library" variant="ghost">
                Library
              </ButtonLink>
            </div>
          </>
        )}
      </Overlay>
    </div>
  )
}

// DemoPlayPage starts an anonymous, clean-profile showcase stream without login or saved-game keys.
export function DemoPlayPage() {
  const { gameId = '' } = useParams()
  const { user } = useMe()
  if (user) return <Navigate to="/library" replace />
  return <PlayScreen gameId={gameId} demo />
}

function formatCountdown(ms: number): string {
  const totalSec = Math.max(0, Math.ceil(ms / 1000))
  const m = Math.floor(totalSec / 60)
  const s = totalSec % 60
  return `${m}:${String(s).padStart(2, '0')}`
}

function PlayScreen({ gameId, demo = false }: { gameId: string; demo?: boolean }) {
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
  // A held Start takes the pad from the game to the controls above it, and gives it back; the
  // ref is what the pad loop reads between renders.
  const [padMenu, setPadMenuState] = useState(false)
  const padMenuRef = useRef(false)
  const setPadMenu = (open: boolean) => {
    padMenuRef.current = open
    setPadMenuState(open)
  }
  const [handoff] = useState<PadHandoff>(() => ({
    toPage: () => padMenuRef.current,
    onHold: () => {
      padMenuRef.current = !padMenuRef.current
      setPadMenuState(padMenuRef.current)
    },
  }))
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
  } = usePlaySession(gameId, attempt, frameRate, video, showStats, handoff, asked || attempt > 0, demo)

  const [demoNow, setDemoNow] = useState(() => Date.now())
  useEffect(() => {
    if (!demo || state.phase !== 'streaming') return
    const id = window.setInterval(() => setDemoNow(Date.now()), 1000)
    return () => window.clearInterval(id)
  }, [demo, state.phase])
  const demoExpiresAt = demo && state.phase === 'streaming' ? (demoSessionStore.load()?.expiresAtMs ?? 0) : 0
  const demoLeftMs = demoExpiresAt > 0 ? Math.max(0, demoExpiresAt - demoNow) : null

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
  const chrome = useChrome(state.phase === 'streaming')
  const [fullscreen, setFullscreen] = useState(false)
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

  // iOS starts a video with sound by itself only soon after a tap, and the steps before the
  // stream (the keys, the check of the home PC) outlast it: the page shows black and stays
  // silent. A refused start waits for the player's tap.
  const [tapToPlay, setTapToPlay] = useState(false)
  useEffect(() => {
    const v = video.current
    if (!v || state.phase !== 'streaming') return
    v.play().then(
      () => setTapToPlay(false),
      (e: unknown) => setTapToPlay(e instanceof DOMException && e.name === 'NotAllowedError'),
    )
  }, [state.phase, stream])
  const playByTap = () => {
    setTapToPlay(false)
    void video.current?.play().catch(() => setTapToPlay(true))
  }

  useEffect(() => {
    // Full screen takes Esc, Tab and the like from the browser for the game where it can (Keyboard
    // Lock, Chromium): the player leaves by holding Esc.
    const keyboardLock = (navigator as Navigator & { keyboard?: { lock?: () => Promise<void>; unlock?: () => void } })
      .keyboard
    const onChange = () => {
      const on = !!document.fullscreenElement
      setFullscreen(on)
      if (on) void keyboardLock?.lock?.().catch(() => {})
      else keyboardLock?.unlock?.()
    }
    document.addEventListener('fullscreenchange', onChange)
    return () => document.removeEventListener('fullscreenchange', onChange)
  }, [])

  // While the game streams the pad is the game's; around it, and while a held Start opened the
  // controls, the pad walks the page's buttons.
  useEffect(
    () => (state.phase === 'streaming' && !padMenu ? suspendPadNavigation() : undefined),
    [state.phase, padMenu],
  )
  // The control the pad was on before the game took it (Leave, while the game connected) lets go
  // of the focus: its ring would hang over the picture.
  useEffect(() => {
    if (state.phase !== 'streaming' || padMenu) return
    const el = document.activeElement
    if (el instanceof HTMLElement && el !== document.body) el.blur()
  }, [state.phase, padMenu])
  // A new phase starts with the pad on the game.
  const [menuPhase, setMenuPhase] = useState(state.phase)
  if (state.phase !== menuPhase) {
    setMenuPhase(state.phase)
    if (padMenu) setPadMenuState(false)
  }
  useEffect(() => {
    padMenuRef.current = padMenu
  }, [padMenu])
  const resume = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    if (padMenu) resume.current?.focus({ preventScroll: true })
  }, [padMenu])

  // An expired login shows its own screen; the site forgets the player as they leave it, so either
  // way on goes through the login.
  useEffect(() => {
    if (state.phase !== 'ended' || state.reason !== 'login') return
    return () => {
      queryClient.setQueryData(['me'], null)
    }
  }, [state, queryClient])

  // Outside play, and while the player types or the pad is on them, the controls always show.
  const controls = chrome || typing || padMenu || state.phase !== 'streaming'
  // The TV app has no keyboard, keeps 30 fps and is always full screen.
  const tv = onTvApp()
  // A screen with a mouse has a keyboard: its keys go to the game, the text panel is for the rest.
  const [keyboard] = useState(() => !tv && window.matchMedia?.('(pointer: fine)').matches === true)
  // The touch gamepad's layout editor, over the game while it streams.
  const [editingTouch, setEditingTouch] = useState(false)
  const touch = useTouchGamepad({
    tv,
    pad,
    streaming: state.phase === 'streaming',
    running: start === 'running',
    covered: typing || padMenu || editingTouch,
  })
  const realPad = touch.realPad
  const touchProfile = useTouchProfile(!demo && !!me)
  // The keys and the mouse are the game's while it streams and no panel is open over it.
  const keysActive = state.phase === 'streaming' && !typing && !padMenu && !tv
  const keysToGame = useRef(keysActive)
  useEffect(() => {
    keysToGame.current = keysActive
  }, [keysActive])
  const keysMouse = useRef<ReturnType<typeof startKeyboardMouse> | null>(null)
  // The microphone, while it is tried out by ?mic=1 (play/microphone.ts).
  const [micOffered] = useState(() => !tv && micAsked(location.search))
  const mic = useMicrophone(peer)
  useEffect(() => {
    const target = video.current
    if (!target || tv) return
    const km = startKeyboardMouse({ send: sendInput, target, active: () => keysToGame.current })
    keysMouse.current = km
    return () => {
      km.stop()
      keysMouse.current = null
    }
  }, [sendInput, tv])
  useEffect(() => {
    if (typing || padMenu) keysMouse.current?.release()
  }, [typing, padMenu])

  const toggleFullscreen = () =>
    document.fullscreenElement ? void document.exitFullscreen() : void document.documentElement.requestFullscreen()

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

      <div
        {...(padMenu ? { role: 'dialog', 'aria-modal': true, 'aria-label': 'Stream controls' } : {})}
        className={`absolute inset-x-0 top-0 flex items-center gap-2 max-sm:gap-1 bg-[linear-gradient(180deg,rgba(0,0,0,0.7),transparent)] p-4 transition-opacity duration-(--dur-slow) ease-out-expo ${
          controls ? 'opacity-100' : 'pointer-events-none opacity-0'
        }`}
      >
        {/* A phone keeps the icons of the bar and their names for the screen reader: the words would
            push the controls off its screen. */}
        <Button variant="quiet" className="text-ink max-sm:px-2.5" onClick={leaveSession}>
          <ChevronLeft className="size-4" aria-hidden /> <span className="max-sm:sr-only">Leave</span>
        </Button>
        {demo && demoLeftMs !== null && (
          <span
            title="Demo sessions run for up to 5 minutes"
            className="tabular inline-flex h-9 items-center gap-1.5 rounded-[8px] bg-black/55 px-3 font-sans text-xs font-semibold text-ember"
          >
            <Clock className="size-3.5" aria-hidden />
            {formatCountdown(demoLeftMs)}
          </span>
        )}
        {padMenu ? (
          <Button
            ref={resume}
            variant="quiet"
            className="text-ink max-sm:px-2.5"
            data-pad-close
            onClick={() => setPadMenu(false)}
          >
            <Gamepad2 className="size-4" aria-hidden /> <span className="max-sm:sr-only">Back to game</span>
            <PadHint label="B" />
          </Button>
        ) : (
          state.phase === 'streaming' &&
          realPad && <span className="text-xs text-ink/60 max-sm:hidden">Hold Start for these buttons</span>
        )}
        <div className="ml-auto flex items-center gap-1">
          {state.phase === 'streaming' && micOffered && (
            <IconButton
              label={
                mic.state === 'on'
                  ? 'Microphone on: turn it off'
                  : mic.state === 'denied'
                    ? 'The browser did not give the microphone'
                    : 'Turn the microphone on'
              }
              onClick={() => void mic.toggle()}
            >
              {mic.state === 'on' ? <Mic className="size-[18px] text-ember" /> : <MicOff className="size-[18px]" />}
            </IconButton>
          )}
          {touch.offered && (
            <IconButton
              label={touch.shown ? 'Hide the touch gamepad' : 'Show the touch gamepad'}
              onClick={touch.toggle}
            >
              <Gamepad2 className={`size-[18px] ${touch.shown ? 'text-ember' : ''}`} />
            </IconButton>
          )}
          {touch.offered && touch.shown && (
            <IconButton label="Edit the touch gamepad" onClick={() => setEditingTouch(true)}>
              <SlidersHorizontal className="size-[18px]" />
            </IconButton>
          )}
          {state.phase === 'streaming' && !tv && !keyboard && (
            <IconButton label="Type text" onClick={() => setTyping((v) => !v)}>
              <Keyboard className="size-[18px]" />
            </IconButton>
          )}
          {state.phase === 'streaming' && !tv && (
            <button
              type="button"
              onClick={toggleFrameRate}
              title={
                frameRate === 'auto'
                  ? 'Auto: 60 fps, 30 only on a very slow network. Switch to 30.'
                  : `${frameRate} fps: kept whatever the network does. Switch to ${nextFrameRate(frameRate) === 'auto' ? 'auto' : `${nextFrameRate(frameRate)} fps`}.`
              }
              className="flex h-10 items-center gap-1.5 press rounded-[8px] px-3 text-sm font-semibold text-ink/85 transition-[background-color,color,transform] duration-(--dur-2) hover:bg-white/10 hover:text-ink active:bg-white/10 max-sm:px-2"
            >
              <Film className="size-4" aria-hidden />
              <span>
                {frameRate === 'auto' ? 'Auto' : frameRate}
                <span className="max-sm:hidden"> fps</span>
              </span>
            </button>
          )}
          {state.phase === 'streaming' && !tv && bigScreen && (
            <button
              type="button"
              onClick={toggleResolution}
              title={
                resolution === 'auto'
                  ? 'Auto: 1440p on this screen where the station allows it. Switch to 1080p from the next game.'
                  : '1080p: a lighter stream. Switch to auto from the next game.'
              }
              className="flex h-10 items-center gap-1.5 press rounded-[8px] px-3 text-sm font-semibold text-ink/85 transition-[background-color,color,transform] duration-(--dur-2) hover:bg-white/10 hover:text-ink active:bg-white/10"
            >
              <Monitor className="size-4" aria-hidden />
              {resolution === 'auto' ? 'Auto res' : '1080p'}
            </button>
          )}
          {statsAllowed && (
            <IconButton label={showStats ? 'Hide stats' : 'Show stats'} onClick={() => setShowStats((v) => !v)}>
              <Activity className="size-[18px]" />
            </IconButton>
          )}
          {!tv && (
            <IconButton label={fullscreen ? 'Exit full screen' : 'Full screen'} onClick={toggleFullscreen}>
              {fullscreen ? <Minimize className="size-[18px]" /> : <Maximize className="size-[18px]" />}
            </IconButton>
          )}
        </div>
      </div>

      {/* The home PC did not pass the owner's check: the game goes on, the player is told. */}
      {state.phase === 'streaming' && trust && !trust.ok && (controls || trustFresh) && (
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

      {typing && state.phase === 'streaming' && (
        <TextPanel
          onSend={(text) => {
            const sent = sendText(text)
            if (sent) setTyping(false)
            return sent
          }}
          onClose={() => setTyping(false)}
        />
      )}

      {showStats && state.phase === 'streaming' && (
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

      {state.phase === 'streaming' && !pad && controls && (
        <div className="absolute inset-x-0 bottom-6 flex justify-center px-4">
          <div className="rounded-full bg-black/75 px-5 py-2.5 backdrop-blur-md">
            <GamepadStatus centered />
          </div>
        </div>
      )}

      {/* The station starts the game once it has the keys of the player's saved games. */}
      {state.phase === 'streaming' && start !== 'running' && (
        <Overlay>
          {untrusted ? (
            <>
              <h1 className="text-[24px] font-bold tracking-[-0.01em]">Steam does not remember you on this server</h1>
              <p className="mt-3 text-[15px] leading-relaxed text-muted">
                The owner has not marked this server as trusted. Steam asks you to sign in with its QR code in the game,
                and signs out of your account when the session ends: your sign-in does not stay here.
              </p>
              <div className="mt-8 flex flex-wrap justify-center gap-3">
                <Button onClick={() => untrusted.answer(true)}>Play</Button>
                <Button variant="ghost" onClick={() => untrusted.answer(false)}>
                  Don’t play
                </Button>
              </div>
            </>
          ) : older ? (
            <>
              <h1 className="text-[24px] font-bold tracking-[-0.01em]">
                These saved games are older than your last ones
              </h1>
              <p className="mt-3 text-[15px] leading-relaxed text-muted">
                {older.copy.offered === 0
                  ? 'The server offers saved games from before they were locked with your password.'
                  : 'The server offers an older copy than your last game on this device made.'}{' '}
                Your last game may not have been saved, or the owner restored an older copy. If you play with it, newer
                progress does not come back.
              </p>
              <div className="mt-8 flex flex-wrap justify-center gap-3">
                <Button onClick={() => older.answer(true)}>Play with it</Button>
                <Button variant="ghost" onClick={() => older.answer(false)}>
                  Don’t play
                </Button>
              </div>
            </>
          ) : (
            <>
              <Spinning />
              {/* The keys wait for the copy of the game that just ended to reach the hub. */}
              <h1 className="mt-7 text-[24px] font-bold tracking-[-0.01em]">
                {saving
                  ? 'Saving your last game'
                  : demo || start === 'starting'
                    ? 'Starting the game'
                    : 'Opening your saved games'}
              </h1>
              <p className="mt-3 text-[15px] text-muted">
                {saving ? 'It has just ended; its saves reach the server in a moment.' : 'This takes a few seconds.'}
              </p>
            </>
          )}
        </Overlay>
      )}

      {state.phase === 'streaming' && start === 'running' && tapToPlay && (
        <Overlay>
          <h1 className="text-[24px] font-bold tracking-[-0.01em]">The game is ready</h1>
          <p className="mt-3 text-[15px] text-muted">This browser starts the picture and sound after a tap.</p>
          <div className="mt-8 flex justify-center">
            <Button onClick={playByTap}>Tap to play</Button>
          </div>
        </Overlay>
      )}

      {state.phase !== 'streaming' && (
        <Overlay note={state.phase === 'ended' ? undefined : <GamepadStatus centered />}>
          {busy ? (
            // One session per player: the other game is ended only when the player says so.
            <>
              <h1 className="text-[24px] font-bold tracking-[-0.01em]">
                {busy.current.name ? `You are still playing ${busy.current.name}` : 'You are still in another game'}
              </h1>
              <p className="mt-3 text-[15px] leading-relaxed text-muted">
                One game runs at a time. End it to start this one: its progress is saved first. A game left without
                ending waits 5 minutes for you.
              </p>
              <div className="mt-8 flex flex-wrap justify-center gap-3">
                <Button onClick={() => busy.answer(true)}>End it and play</Button>
                <Button
                  variant="ghost"
                  onClick={() => {
                    busy.answer(false)
                    navigate(`/session/${busy.current.gameId}`, { state: PLAY_ASK })
                  }}
                >
                  {busy.current.name ? `Back to ${busy.current.name}` : 'Back to it'}
                </Button>
              </div>
            </>
          ) : state.phase === 'ended' ? (
            <>
              <h1 className="text-[28px] font-bold tracking-[-0.02em]">{state.title || ENDED[state.reason].title}</h1>
              <p className="mt-3 text-[15px] leading-relaxed text-muted">
                {state.reason === 'error'
                  ? state.message
                  : demo && state.reason === 'restart'
                    ? 'The 5-minute demo session ended or the game was closed.'
                    : ENDED[state.reason].text}
              </p>
              <div className="mt-8 flex flex-wrap justify-center gap-3">
                {!demo && state.reason === 'login' ? (
                  <ButtonLink to={`/login?next=/session/${gameId}`}>Log in</ButtonLink>
                ) : state.reason !== 'blocked' ? (
                  <Button onClick={() => setAttempt((n) => n + 1)}>Start again</Button>
                ) : null}
                <ButtonLink ref={library} to={demo ? '/demo' : '/library'} variant="ghost">
                  {demo ? 'Demo' : 'Library'}
                </ButtonLink>
              </div>
            </>
          ) : (
            <>
              <Spinning />
              <h1 className="mt-7 text-[24px] font-bold tracking-[-0.01em]">
                {state.phase === 'binding' && saving
                  ? 'Saving your last game'
                  : state.phase === 'binding'
                    ? 'Starting the game on the server'
                    : state.phase === 'connecting'
                      ? 'Connecting to the stream'
                      : 'Connection lost. Reconnecting'}
              </h1>
              <p className="mt-3 text-[15px] text-muted">
                {state.phase === 'reconnecting'
                  ? `Attempt ${state.attempt}. The game is paused and waits for you for 5 minutes.`
                  : state.phase === 'binding' && saving
                    ? 'It has just ended; its saves reach the server in a moment.'
                    : 'This takes a few seconds.'}
              </p>
            </>
          )}
        </Overlay>
      )}
    </div>
  )
}

function Spinning() {
  return (
    <span className="size-9 animate-spin rounded-full border-[3px] border-white/15 border-t-ember motion-reduce:animate-none" />
  )
}

function Overlay({ children, note }: { children: ReactNode; note?: ReactNode }) {
  return (
    <div className="absolute inset-0 isolate bg-ground/85">
      <PixelField fixed={false} at="50% 45%" />
      {/* Centred while it fits; taller than the screen (the saves' form in a phone's browser tab,
          a phone on its side) it scrolls from its top instead of losing both ends. */}
      <div data-pad-scroll className="absolute inset-0 overflow-y-auto px-6">
        <div
          className="flex min-h-full flex-col items-center justify-center py-6 text-center"
          role="status"
          aria-live="polite"
        >
          {/* Balanced lines: a heading does not leave its last word alone on a line. A heading may run
            wider than the column, up to the screen's edge, and breaks only where the screen is too
            narrow for it. A text runs as wide as a long heading, not in a narrow column of many lines. */}
          <div className="flex max-w-[460px] flex-col items-center text-balance [&>h1]:w-max [&>h1]:max-w-[calc(100vw-3rem)] [&>p]:w-max [&>p]:max-w-[min(48rem,calc(100vw-3rem))]">
            {children}
          </div>
          {/* The gamepad line is wider than the title column. Outside it, the line stays whole
            until the screen itself is narrower. */}
          {note && <div className="mt-8 w-max max-w-[calc(100vw-3rem)]">{note}</div>}
        </div>
      </div>
    </div>
  )
}

function IconButton({ label, onClick, children }: { label: string; onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      onClick={onClick}
      className="press grid size-10 place-items-center rounded-[8px] text-ink/85 transition-[background-color,color,transform] duration-(--dur-2) hover:bg-white/10 hover:text-ink active:bg-white/10"
    >
      {children}
    </button>
  )
}

// TextPanel lets a player without a keyboard type text into the game, such as a character's
// name: select the game's text field with the gamepad first, then send.
function TextPanel({ onSend, onClose }: { onSend: (text: string) => boolean; onClose: () => void }) {
  const [text, setText] = useState('')
  const [error, setError] = useState<string>()
  const submit = (e: { preventDefault: () => void }) => {
    e.preventDefault()
    const problem = textProblem(text)
    if (problem) return setError(problem)
    if (!onSend(text)) setError('The game is not connected yet.')
  }
  return (
    <form
      onSubmit={submit}
      className="absolute top-16 left-1/2 w-[min(420px,calc(100%-32px))] -translate-x-1/2 rounded-xl bg-black/80 p-4 backdrop-blur-md"
    >
      <Field
        label="Type into the game"
        name="game-text"
        autoFocus
        autoComplete="off"
        autoCapitalize="none"
        spellCheck={false}
        maxLength={MAX_TEXT}
        value={text}
        onChange={(e) => {
          setText(e.target.value)
          setError(undefined)
        }}
        error={error}
        hint="Select the game's text field first. Latin letters, digits and symbols."
      />
      <div className="mt-2 flex justify-end gap-2">
        <Button type="button" variant="quiet" onClick={onClose}>
          Cancel
        </Button>
        <Button type="submit">Send</Button>
      </div>
    </form>
  )
}
