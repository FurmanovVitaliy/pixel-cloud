// Whether the player asked their system for less movement. Asked at the moment of a move, so a change of
// the setting counts at once.
export const reducedMotion = () => window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false
