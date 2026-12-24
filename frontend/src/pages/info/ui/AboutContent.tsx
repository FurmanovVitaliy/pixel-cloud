import { ShieldCheck } from 'lucide-react'
import { PixelArrow } from '@/shared/ui/PixelArrow'

const PARAGRAPHS = [
  'PixelCloud is a cloud gaming project: a game runs on a home PC, and you play it from a browser with a gamepad. The picture and the sound come to the browser as a live video stream; the gamepad goes back the other way.',
  'It is a personal project, built and run for personal use. It is not a commercial service: nothing is sold here, and there are no paid features or ads.',
  'Accounts are created only by invitation.',
]

// The About tab of the Info page.
export function AboutContent() {
  return (
    <div className="info-list">
      <div className="info-lead">
        {PARAGRAPHS.map((p) => (
          <p key={p}>{p}</p>
        ))}
      </div>
      <a href="#legal" className="info-row">
        <ShieldCheck aria-hidden size={19} strokeWidth={1.7} />
        <span>What the site keeps of your data</span>
        <small>Legal</small>
        <i aria-hidden>
          <PixelArrow back />
        </i>
      </a>
    </div>
  )
}
