import { PixelArrow } from '@/shared/ui/PixelArrow'

// What is open on a tab: one name at a time, so the list keeps to the screen. undefined until the
// reader picks: the first of the tab is open then. The page keeps it, so the text that leaves on a
// tab change leaves as it was.
export type Asked = [string | undefined, (name: string) => void]

type Props = {
  title?: string
  items: [name: string, text: string | string[]][]
  open: string
  onOpen: Asked[1]
}

// A list of names (questions, parts of a document) with the text of the open one under it.
export function AskList({ title, items, open, onOpen }: Props) {
  return (
    <section className="info-part">
      {title && <h2>{title}</h2>}
      <div className="info-list info-asks">
        {items.map(([name, text]) => (
          <details
            key={name}
            className="info-ask"
            open={open === name}
            onToggle={(e) => {
              // The one open from the start is not a pick.
              const isOpen = e.currentTarget.open
              if (isOpen !== (open === name)) onOpen(isOpen ? name : '')
            }}
          >
            {/* The gamepad walks to what has a tabindex. */}
            <summary tabIndex={0}>
              <i aria-hidden>
                <PixelArrow back />
              </i>
              {name}
            </summary>
            <div>
              {[text].flat().map((p) => (
                <p key={p}>{p}</p>
              ))}
            </div>
          </details>
        ))}
      </div>
    </section>
  )
}
