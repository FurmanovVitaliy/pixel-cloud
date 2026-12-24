import { useQuery } from '@tanstack/react-query'
import { gamesApi } from '@/shared/api/games'
import { useMe } from '@/entities/viewer'
import { useRegistration } from '@/features/auth'
import { AskList, type Asked } from './AskList'

type QA = [string, string]

// How an account is made: by invitation, or by anyone when auth's registration is open.
const ACCOUNT_INVITED: QA = [
  'How do I get an account?',
  'By invitation: ask the site operator or an existing player for an invite link. Registration without one is closed.',
]
const ACCOUNT_OPEN: QA = [
  'How do I get an account?',
  'Create one on the sign-up page with your email; no invite is needed.',
]

// What every player meets, in either mode.
const GENERAL: QA[] = [
  [
    'What do I need to play?',
    'A browser and a gamepad. Connect the gamepad before you start and press any button on it so the browser sees it. Keyboard and mouse do not control games yet; for a name or a chat line, press “Type text” in the game.',
  ],
  [
    'Where do the games run?',
    'On the operator’s gaming PCs (stations). The library shows the games those stations have; when they are off, the library is empty and nothing can start.',
  ],
  [
    'Is my progress saved?',
    'Yes. Your saves go with you: whichever PC you play on next, they are there. They are encrypted before they leave the PC.',
  ],
  [
    'What happens if the connection drops?',
    'The game pauses and waits for you for 5 minutes. Open the page again — or press “Back to your game” on the home page — and it continues where you left it.',
  ],
  [
    'How do I quit a game?',
    'Quit it from the game’s own menu. Closing the tab only pauses it; the session ends by itself after 5 minutes.',
  ],
  [
    'Can I play two games at once?',
    'No, one game at a time. To start another, quit the first or wait 5 minutes after leaving its page.',
  ],
  [
    'It says the PC is busy.',
    'Each PC runs a limited number of games at once. Wait for another player to finish and try again.',
  ],
  [
    'The picture is blurry or stutters.',
    'The stream follows your connection: on a weak network it lowers the quality rather than freeze. Wi-Fi close to the router or a cable helps most.',
  ],
]

// The steam mode's own questions.
const STEAM: QA[] = [
  [
    'Which games can I play?',
    'The Steam games your own Steam account owns and the home PCs have installed. The others are shown dimmed, with a link to their Steam store page.',
  ],
  [
    'How do I link my Steam account?',
    'On your account page, press “Link Steam”. You sign in on Steam’s own page; we never see your Steam password.',
  ],
  [
    'My games are not shown as mine.',
    'Your Steam profile probably hides them. In Steam’s privacy settings set “Game details” to Public, then press “Check again” in the library. A game you just bought may take a moment: press “Refresh”.',
  ],
  [
    'Steam asks me to sign in when the game starts.',
    'The game runs under your own Steam account, so the first time Steam asks you to sign in, in the game’s window. Scan the QR code with the Steam app on your phone.',
  ],
  [
    'Can I play games shared with me through Steam Family?',
    'Not yet: Steam does not tell us about shared games, so only the ones your own account owns can be started.',
  ],
  [
    'Steam says my account is playing elsewhere.',
    'One Steam account plays one game at a time. Quit the game on your other device, or choose to continue here.',
  ],
]

// The FAQ tab of the Info page. The mode comes with the library, which only a logged-in player
// reads; the library page has usually loaded it already.
export function FaqContent({ asked }: { asked: Asked }) {
  const { user } = useMe()
  const catalog = useQuery({ queryKey: ['catalog'], queryFn: gamesApi.list, enabled: !!user })
  const steam = catalog.data?.mode === 'MODE_STEAM'
  const { inviteRequired } = useRegistration()
  const general = [GENERAL[0]!, inviteRequired ? ACCOUNT_INVITED : ACCOUNT_OPEN, ...GENERAL.slice(1)]

  const [picked, pick] = asked
  const open = picked ?? (steam ? STEAM : general)[0]![0]

  return (
    <div className="info-faq">
      {steam && <AskList title="Steam" items={STEAM} open={open} onOpen={pick} />}
      <AskList title={steam ? 'Playing' : undefined} items={general} open={open} onOpen={pick} />
    </div>
  )
}
