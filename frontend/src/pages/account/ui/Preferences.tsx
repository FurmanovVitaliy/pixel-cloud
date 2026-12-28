import { Vibrate, Volume2 } from 'lucide-react'
import { LibrarySettings } from '@/features/library-settings'
import { usePreference } from '@/shared/lib/interfacePrefs'

function Feedback({ sound = false }: { sound?: boolean }) {
  const [value, set] = usePreference(sound ? 'sounds' : 'haptics')
  const Icon = sound ? Volume2 : Vibrate
  const on = value !== 'Off'
  return (
    <button
      type="button"
      className="account-row"
      role="switch"
      data-pad-key={sound ? 'sounds' : 'haptics'}
      aria-checked={on}
      onClick={() => set(on ? 'Off' : 'On')}
      title="Applies to gamepad navigation"
    >
      <Icon aria-hidden size={19} strokeWidth={1.7} className="text-muted" />
      <span className="flex-1">{sound ? 'Gamepad sounds' : 'Gamepad haptics'}</span>
      <i aria-hidden />
    </button>
  )
}

export function Preferences() {
  return (
    <section data-pad-column className="account-preferences">
      <h2>Preferences</h2>
      <div className="account-list">
        <Feedback sound />
        <Feedback />
        <LibrarySettings row />
      </div>
    </section>
  )
}
