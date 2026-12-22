import { PROSE } from './prose'

const PARAGRAPHS = [
  'PixelCloud is a cloud gaming project: a game runs on a home PC, and you play it from a browser with a gamepad. The picture and the sound come to the browser as a live video stream; the gamepad goes back the other way.',
  'It is a personal project, built and run for personal use. It is not a commercial service: nothing is sold here, and there are no paid features or ads.',
  'Accounts are created only by invitation.',
]

// The About tab of the Info page.
export function AboutContent() {
  return (
    <div className={`${PROSE} space-y-3`}>
      {PARAGRAPHS.map((p) => (
        <p key={p} className="text-[15px] leading-relaxed text-muted sm:text-[16px]">
          {p}
        </p>
      ))}
      <p className="text-[15px] leading-relaxed text-muted sm:text-[16px]">
        What the site keeps of your data is in the{' '}
        <a
          href="#legal"
          className="transition-colors duration-(--dur-2) ease-out-expo text-ink underline-offset-4 hover:underline"
        >
          Legal
        </a>{' '}
        tab.
      </p>
    </div>
  )
}
