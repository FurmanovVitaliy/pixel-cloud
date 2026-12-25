import { reducedMotion } from './reducedMotion'

// A short, dying shake: a "no" that the eye catches at once, and a phone that can buzz (Android)
// feels it too. Only transform; none under reduced motion, and none in a browser without the Web
// Animations API (nor in the test DOM).
export function shake(el: Element | null | undefined, reach = 8) {
  if (!el?.animate || reducedMotion()) return
  navigator.vibrate?.([14, 50, 14])
  el.animate(
    [0, -reach, reach, -reach * 0.6, reach * 0.3, 0].map((x) => ({ transform: `translateX(${x}px)` })),
    { duration: 420, easing: 'cubic-bezier(0.36, 0.07, 0.19, 0.97)' },
  )
}
