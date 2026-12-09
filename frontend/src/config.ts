// The portal is one app of the auth service. Its id is fixed here rather than chosen by the
// user: other apps on the same network get their own ids and sessions.
export const APP_ID = 1

// What a connection goes through until the hub's list arrives, and when it does not
// (GET /play/ice-servers): the station's default session.ice_servers.
export const ICE_SERVERS: RTCIceServer[] = [{ urls: 'stun:stun.l.google.com:19302' }]

// Accounts are created only with an invite; auth's registration.open turns it off,
// and then this should be false too.
export const INVITE_ONLY = true

// The FAQ tab of the Info page is shown unless the build sets VITE_SHOW_FAQ=false (in
// .env.local or the environment of `npm run dev` / `npm run build`).
export const SHOW_FAQ = import.meta.env.VITE_SHOW_FAQ !== 'false'

// How long the hub keeps a session without a connected client.
export const RECONNECT_WINDOW_MS = 5 * 60 * 1000

// The owner's public key, base64, built in from VITE_OWNER_KEY (owner.pub, publish.sh): the
// play page checks the home PC's certificate with it. Empty, every check warns.
export const OWNER_KEY: string = import.meta.env.VITE_OWNER_KEY ?? ''

// The stats button of the play page (and the measuring it sends to the station) is shown to
// every player unless the build sets VITE_STATS_FOR_ALL=false; then only admins have it.
export const STATS_FOR_ALL = import.meta.env.VITE_STATS_FOR_ALL !== 'false'
