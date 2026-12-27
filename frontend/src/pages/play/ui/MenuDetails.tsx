import type { ReactNode } from 'react'

export interface MenuFacts {
  // The real one: the gamepad drawn on the screen has a tile of its own.
  pad: Gamepad | null
  keyboard: boolean
  statsKey: boolean
  // The game runs in Steam, which has a menu of its own.
  steam: boolean
}

const Fact = ({ name, children, on }: { name: string; children: ReactNode; on?: boolean }) => (
  <div>
    <dt>{name}</dt>
    <dd data-on={on || undefined}>{children}</dd>
  </div>
)

// MenuDetails is what the game is played with, and the shortcuts.
export function MenuDetails({ pad, keyboard, statsKey, steam }: MenuFacts) {
  return (
    <div className="menu-more">
      <section>
        <h3>Controllers</h3>
        <dl className="menu-facts">
          <Fact name="Gamepad" on={!!pad}>
            {pad ? pad.id.replace(/\s*\(.*\)\s*$/, '') : 'Connect one, press any button'}
          </Fact>
          {keyboard && (
            <>
              <Fact name="Keyboard" on>
                Goes to the game
              </Fact>
              <Fact name="Mouse" on>
                Click the game to use it
              </Fact>
            </>
          )}
        </dl>
      </section>
      <section>
        <h3>Shortcuts</h3>
        <dl className="menu-facts">
          <Fact name="This menu">
            {keyboard && <kbd>Ctrl M</kbd>}
            <kbd>Hold Start</kbd>
          </Fact>
          {keyboard && statsKey && (
            <Fact name="Stream stats">
              <kbd>Ctrl H</kbd>
            </Fact>
          )}
          {keyboard && (
            <Fact name="Let go of the mouse">
              <kbd>Esc</kbd>
            </Fact>
          )}
          {steam && (
            <Fact name="Steam’s menu">
              <kbd>Back + Start</kbd>
            </Fact>
          )}
        </dl>
      </section>
    </div>
  )
}
