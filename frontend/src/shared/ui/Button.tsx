import type { ButtonHTMLAttributes, Ref } from 'react'
import { Link, type LinkProps } from 'react-router'
import { buttonBase as base } from './classes'

type Variant = 'primary' | 'outline' | 'ghost' | 'quiet'

const variants: Record<Variant, string> = {
  // The amber button: the one action that matters on the screen.
  primary:
    'bg-ember px-5 font-[760]! text-ground hover:bg-spark active:bg-spark disabled:bg-raised disabled:text-muted disabled:opacity-100',
  // Framed buttons stand on the ground colour, so the pixel field does not show through.
  outline: 'border border-line bg-ground px-4 text-ink hover:bg-surface active:bg-surface',
  ghost: 'px-4 text-ink hover:bg-white/8 active:bg-white/8',
  quiet:
    'border border-line bg-ground px-4 text-muted hover:bg-surface hover:text-ink active:bg-surface active:text-ink',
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
