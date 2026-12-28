import { describe, expect, it } from 'vitest'
import type { PlayerDevice } from '@/shared/api/keys'
import { fromBase64, newDataKey, newDeviceKey, rawPublicKey, toBase64, unwrapDataKey, wrapDataKey } from '../lib/crypto'
import type { Unlocked } from './manager'
import { openSignIn, rewrapSignIn, sealSignIn } from './steamSignIn'

async function device(id: string) {
  const pair = await newDeviceKey(false)
  const record: PlayerDevice = {
    id,
    name: id,
    kind: 'browser',
    createdAt: '0',
    publicKey: toBase64(await rawPublicKey(pair.publicKey)),
    endorsement: '',
    wrappedIdentity: '',
  }
  const unlocked: Unlocked = {
    player: 'user_1',
    device: record,
    devicePrivate: pair.privateKey,
    identityPrivate: pair.privateKey,
  }
  return { record, unlocked }
}

const files = { 'local.vdf': btoa('token'), 'config/loginusers.vdf': btoa('users') }

describe('the Steam sign-in', () => {
  it('opens on each device it is sealed for, and on a device given its key later', async () => {
    const [here, phone, laptop] = await Promise.all([device('dev-1'), device('dev-2'), device('dev-3')])
    const signIn = await sealSignIn(files, [here.record, phone.record], 'user_1', '5')

    expect(await openSignIn(signIn, phone.unlocked, 'user_1')).toEqual(files)
    expect(await openSignIn(signIn, laptop.unlocked, 'user_1')).toBeUndefined()
    expect(await openSignIn(undefined, here.unlocked, 'user_1')).toBeUndefined()

    const given = await rewrapSignIn(signIn, here.unlocked, 'user_1', laptop.record.publicKey)
    expect(given?.version).toBe('5')
    const withLaptop = { ...signIn, wraps: { ...signIn.wraps, [laptop.record.id]: given!.wrap } }
    expect(await openSignIn(withLaptop, laptop.unlocked, 'user_1')).toEqual(files)
  })

  it('does not pass for another version or player', async () => {
    const here = await device('dev-1')
    const signIn = await sealSignIn(files, [here.record], 'user_1', '5')
    await expect(openSignIn({ ...signIn, version: '4' }, here.unlocked, 'user_1')).rejects.toThrow()
    await expect(openSignIn(signIn, here.unlocked, 'user_2')).rejects.toThrow()
  })

  // A data key goes to any station that passes the check; the sign-in's key must never come out
  // of a wrap as one, nor a data key's wrap open the sign-in.
  it('keeps its key apart from the data keys', async () => {
    const here = await device('dev-1')
    const signIn = await sealSignIn(files, [here.record], 'user_1', '5')
    const publicKey = fromBase64(here.record.publicKey)
    await expect(
      unwrapDataKey(here.unlocked.devicePrivate, publicKey, fromBase64(signIn.wraps['dev-1']!), 'user_1'),
    ).rejects.toThrow()

    const dataWrap = toBase64(await wrapDataKey(publicKey, newDataKey(), 'user_1'))
    await expect(openSignIn({ ...signIn, wraps: { 'dev-1': dataWrap } }, here.unlocked, 'user_1')).rejects.toThrow()
  })
})
