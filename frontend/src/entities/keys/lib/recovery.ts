// The recovery code: 20 random bytes the player writes down, in Crockford's base32 in
// groups of four. It is the secret the recovery device's private key is sealed under, so it opens
// the player's data when every other device is lost. Typing it, case, spaces and dashes do not
// matter, and the letters O, I and L read as 0, 1 and 1.

const ALPHABET = '0123456789ABCDEFGHJKMNPQRSTVWXYZ'
const CODE_BYTES = 20

function encode(bytes: Uint8Array): string {
  let bits = 0
  let value = 0
  let out = ''
  for (const b of bytes) {
    value = (value << 8) | b
    bits += 8
    while (bits >= 5) {
      out += ALPHABET[(value >>> (bits - 5)) & 31]
      bits -= 5
    }
  }
  if (bits > 0) out += ALPHABET[(value << (5 - bits)) & 31]
  return out
}

export function newRecoveryCode(): string {
  const digits = encode(crypto.getRandomValues(new Uint8Array(CODE_BYTES)))
  return digits.match(/.{1,4}/g)!.join('-')
}

// recoverySecret reads a typed recovery code back into its bytes.
export function recoverySecret(code: string): Uint8Array<ArrayBuffer> {
  const digits = code.toUpperCase().replace(/[\s-]/g, '').replace(/O/g, '0').replace(/[IL]/g, '1')
  if (digits.length !== Math.ceil((CODE_BYTES * 8) / 5)) throw new Error('A recovery code has 32 characters.')
  const out = new Uint8Array(CODE_BYTES)
  let bits = 0
  let value = 0
  let at = 0
  for (const c of digits) {
    const v = ALPHABET.indexOf(c)
    if (v < 0) throw new Error(`“${c}” is not in a recovery code.`)
    value = ((value << 5) | v) & 0xffff
    bits += 5
    if (bits >= 8) {
      out[at++] = (value >>> (bits - 8)) & 0xff
      bits -= 8
    }
  }
  return out
}
