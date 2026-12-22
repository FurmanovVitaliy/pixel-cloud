import type { ButtonHTMLAttributes, Ref } from 'react'
import { Link, type LinkProps } from 'react-router'
import { buttonBase as base } from './classes'

type Variant = 'primary' | 'outline' | 'ghost' | 'quiet' | 'pill'

const variants: Record<Variant, string> = {
  // The white pill of the reference design: the one action that matters on the screen. A touch
  // screen has no hover to say it is live, so it breathes a soft light there (glow-pulse).
  primary:
    'glow-pulse h-12 rounded-[8px] bg-ink px-5 text-[15px] text-ground shadow-[0_8px_24px_-10px_rgba(243,241,236,0.3)] hover:bg-white hover:shadow-[0_10px_30px_-8px_rgba(243,241,236,0.45)] active:bg-white disabled:bg-raised disabled:text-muted disabled:opacity-100 disabled:shadow-none',
  // Framed buttons stand on the ground colour, so the pixel field does not show through.
  // Every secondary action beside a field or under a text: the field's height, the quiet
  // button's lettering, so all the framed buttons read as one family.
  outline:
    'h-12 rounded-[8px] border border-line bg-ground px-5 text-[13px] text-ink hover:bg-surface active:bg-surface',
  ghost: 'h-12 rounded-[8px] px-5 text-[15px] text-ink hover:bg-white/8 active:bg-white/8',
  // The redesigned screens' one action: the clean white pill. Under a mouse it cools towards the ice
  // accent and a thin cold ring comes up round it (white on near-white read as no hover at all);
  // its size never changes.
  pill: 'h-12 rounded-full bg-ink px-6 text-[15px] text-ground hover:bg-[#d9eeff] hover:shadow-[0_0_0_4px_rgb(124_196_255/0.22),0_10px_32px_-12px_rgb(124_196_255/0.55)] active:bg-[#d9eeff] disabled:opacity-100',
  quiet:
    'tap-44 h-9 rounded-[8px] border border-line bg-ground px-5 text-[13px] text-muted hover:bg-surface hover:text-ink active:bg-surface active:text-ink',
}

export function Button({
  variant = 'primary',
  className = '',
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant; ref?: Ref<HTMLButtonElement> }) {
  return <button className={`${base} ${variants[variant]} ${className}`} {...props} />
}

export function ButtonLink({
  variant = 'primary',
  className = '',
  ...props
}: LinkProps & { variant?: Variant; ref?: Ref<HTMLAnchorElement> }) {
  return <Link className={`${base} ${variants[variant]} ${className}`} {...props} />
}
