import type { LocalKeys, Passkeys, Pin } from './manager'

// The browser's side of the player's keys: this browser's own device key in IndexedDB, kept as a
// CryptoKey it cannot export, the pinned identity key in localStorage, and passkeys' PRF secrets
// through WebAuthn.

const DB = 'pixelcloud-keys'
const STORE = 'devices'

function openDb(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(DB, 1)
    req.onupgradeneeded = () => req.result.createObjectStore(STORE)
    req.onsuccess = () => resolve(req.result)
    req.onerror = () => reject(req.error)
  })
}

async function inStore<T>(mode: IDBTransactionMode, run: (store: IDBObjectStore) => IDBRequest<T>): Promise<T> {
  const db = await openDb()
  try {
    return await new Promise<T>((resolve, reject) => {
      const req = run(db.transaction(STORE, mode).objectStore(STORE))
      req.onsuccess = () => resolve(req.result)
      req.onerror = () => reject(req.error)
    })
  } finally {
    db.close()
  }
}

const pinKey = (account: string) => `pixelcloud.identity.${account}`

export const browserKeys: LocalKeys = {
  async device(player) {
    try {
      return (
        ((await inStore('readonly', (s) => s.get(player))) as { id: string; privateKey: CryptoKey } | undefined) ?? null
      )
    } catch {
      return null // a private window or blocked storage: this browser keeps no key
    }
  },
  async saveDevice(player, id, privateKey) {
    await inStore('readwrite', (s) => s.put({ id, privateKey }, player))
  },
  pinned(account) {
    try {
      const raw = localStorage.getItem(pinKey(account))
      return raw ? (JSON.parse(raw) as Pin) : null
    } catch {
      return null
    }
  },
  pin(account, pin) {
    try {
      localStorage.setItem(pinKey(account), JSON.stringify(pin))
    } catch {
      // without storage the next visit pins again
    }
  },
}

// The PRF input: any fixed value; the passkey turns it into a secret of its own.
const PRF_SALT = new TextEncoder().encode('pixel-cloud prf v1')

const toBase64Url = (bytes: ArrayBuffer) =>
  btoa(String.fromCharCode(...new Uint8Array(bytes)))
    .replace(/\+/g, '-')
    .replace(/\//g, '_')
    .replace(/=+$/, '')
const fromBase64Url = (text: string) =>
  Uint8Array.from(atob(text.replace(/-/g, '+').replace(/_/g, '/')), (c) => c.charCodeAt(0))

// The browser tells only that the phone did not finish (NotAllowedError): cancelled, timed out,
// Bluetooth off, or a password manager that gives no secret over a QR code, as Apple Passwords
// seemed to, where Google Password Manager does.
function phoneDidNotFinish(err: unknown, creating: boolean): never {
  if (err instanceof DOMException && err.name === 'NotAllowedError') {
    throw new Error(
      creating
        ? 'Your phone did not finish. Try again with Bluetooth on, and save the passkey in Google Password Manager (Chrome): Apple Passwords may not work here.'
        : 'Your phone did not finish. Try again with Bluetooth on.',
    )
  }
  throw err
}

interface PrfResults {
  prf?: { enabled?: boolean; results?: { first?: ArrayBuffer } }
}

async function prfSecret(
  allow: string[],
  creating = false,
): Promise<{ credentialId: string; secret: Uint8Array<ArrayBuffer> }> {
  const credential = (await navigator.credentials
    .get({
      publicKey: {
        challenge: crypto.getRandomValues(new Uint8Array(32)),
        allowCredentials: allow.map((id) => ({ type: 'public-key', id: fromBase64Url(id) })),
        userVerification: 'required',
        extensions: { prf: { eval: { first: PRF_SALT } } } as AuthenticationExtensionsClientInputs,
      },
    })
    .catch((err: unknown) => phoneDidNotFinish(err, creating))) as PublicKeyCredential | null
  const first = (credential?.getClientExtensionResults() as PrfResults | undefined)?.prf?.results?.first
  if (!credential || !first) throw new Error('This passkey cannot keep your data: it gives no secret (PRF).')
  return { credentialId: toBase64Url(credential.rawId), secret: new Uint8Array(first) }
}

export const browserPasskeys: Passkeys = {
  // Any browser with WebAuthn makes a passkey: on a PC without one of its own the browser offers
  // the player's phone by a QR code, so the passkey goes with the player.
  async supported() {
    return typeof window !== 'undefined' && !!window.PublicKeyCredential
  },
  async create(account) {
    const created = (await navigator.credentials
      .create({
        publicKey: {
          rp: { name: 'PixelCloud' },
          // The password manager shows the player's login, not the hub's name of them.
          user: {
            id: crypto.getRandomValues(new Uint8Array(16)),
            name: account,
            displayName: `PixelCloud saves — ${account}`,
          },
          challenge: crypto.getRandomValues(new Uint8Array(32)),
          pubKeyCredParams: [
            { type: 'public-key', alg: -7 },
            { type: 'public-key', alg: -257 },
          ],
          authenticatorSelection: { residentKey: 'required', userVerification: 'required' },
          extensions: { prf: {} } as AuthenticationExtensionsClientInputs,
        },
      })
      .catch((err: unknown) => phoneDidNotFinish(err, true))) as PublicKeyCredential | null
    if (!created) throw new Error('No passkey was made.')
    if ((created.getClientExtensionResults() as PrfResults).prf?.enabled === false) {
      throw new Error('This passkey cannot keep your data: it gives no secret (PRF). Save it in another place.')
    }
    // The secret comes from a sign-in with the new passkey, never from its creation: a passkey has
    // one secret with the player's face or finger and another without, and a creation may give
    // the other one (Google Password Manager); the keys would then not open again.
    return prfSecret([toBase64Url(created.rawId)], true)
  },
  secret: prfSecret,
}
