import { describe, expect, it } from 'vitest'
import { checkStation, handshakeMessage, sdpFingerprint, type CheckInput } from './stationTrust'

const toBase64 = (bytes: ArrayBuffer | Uint8Array) => btoa(String.fromCharCode(...new Uint8Array(bytes)))

const stationPrint = 'sha-256 ' + 'AB:'.repeat(31) + 'CD'
const playerPrint = 'sha-256 ' + '01:'.repeat(31) + '02'
const offerSdp = `v=0\r\na=fingerprint:sha-256 ${'ab:'.repeat(31)}cd\r\n`
const answerSdp = `v=0\r\na=fingerprint:sha-256 ${'01:'.repeat(31)}02\r\n`

async function keyPair() {
  const pair = (await crypto.subtle.generateKey({ name: 'Ed25519' }, true, ['sign', 'verify'])) as CryptoKeyPair
  return { pair, publicKey: toBase64(await crypto.subtle.exportKey('raw', pair.publicKey)) }
}

const sign = async (key: CryptoKey, data: Uint8Array<ArrayBuffer>) =>
  toBase64(await crypto.subtle.sign({ name: 'Ed25519' }, key, data))

// A world of an owner, a station it certified and a station that answers with the given key.
async function world(extra: Record<string, unknown> = {}) {
  const owner = await keyPair()
  const station = await keyPair()
  const body = new TextEncoder().encode(
    JSON.stringify({ name: 'alice-pc', identity: station.publicKey, fingerprint: stationPrint, ...extra }),
  )
  const stationCert = JSON.stringify({ body: toBase64(body), signature: await sign(owner.pair.privateKey, body) })
  const answeringWith =
    (key: CryptoKey): CheckInput['ask'] =>
    (nonce) =>
      sign(key, handshakeMessage(nonce, stationPrint, playerPrint))
  const input: CheckInput = {
    ownerKey: owner.publicKey,
    stationCert,
    offerSdp,
    answerSdp,
    ask: answeringWith(station.pair.privateKey),
  }
  return { owner, station, input, answeringWith }
}

describe('sdpFingerprint', () => {
  it('reads the first fingerprint in the station’s form', () => {
    expect(sdpFingerprint(offerSdp)).toBe(stationPrint)
    expect(sdpFingerprint('v=0\r\n')).toBe('')
  })
})

describe('checkStation', () => {
  it('trusts the station the owner certified when it signs the nonce', async () => {
    const { input } = await world()
    expect(await checkStation(input)).toEqual({ ok: true, station: 'alice-pc', trusted: false })
  })

  it('reads the owner’s trust with the Steam sign-in from the certificate', async () => {
    expect(await checkStation((await world({ trusted: true })).input)).toEqual({
      ok: true,
      station: 'alice-pc',
      trusted: true,
    })
    // Only a true is the owner's word: anything else in a certificate is not.
    expect(await checkStation((await world({ trusted: 'yes' })).input)).toMatchObject({ trusted: false })
  })

  it('warns when the certificate is not the owner’s', async () => {
    const { input } = await world()
    const stranger = await keyPair()
    expect(await checkStation({ ...input, ownerKey: stranger.publicKey })).toEqual({
      ok: false,
      reason: 'the station certificate is not signed by the owner',
    })
  })

  it('warns when the offer comes from another DTLS certificate', async () => {
    const { input } = await world()
    const other = `v=0\r\na=fingerprint:sha-256 ${'EE:'.repeat(31)}EE\r\n`
    expect((await checkStation({ ...input, offerSdp: other })).ok).toBe(false)
  })

  it('warns when another key answers the handshake', async () => {
    const { input, answeringWith } = await world()
    const thief = await keyPair()
    expect(await checkStation({ ...input, ask: answeringWith(thief.pair.privateKey) })).toEqual({
      ok: false,
      reason: 'the server could not prove who it is',
    })
  })

  it('warns without a certificate, an owner key or an answer', async () => {
    const { input } = await world()
    expect((await checkStation({ ...input, stationCert: '' })).ok).toBe(false)
    expect((await checkStation({ ...input, ownerKey: '' })).ok).toBe(false)
    expect(await checkStation({ ...input, ask: () => Promise.reject(new Error('no answer')) })).toEqual({
      ok: false,
      reason: 'no answer',
    })
  })
})
