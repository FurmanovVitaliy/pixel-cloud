import { describe, expect, it } from 'vitest'
import {
  deviceMessage,
  fromBase64,
  importDevicePrivateKey,
  newDataKey,
  newDeviceKey,
  newIdentityKey,
  openPrivateKey,
  rawPublicKey,
  recoveryMessage,
  revokeMessage,
  sealPrivateKey,
  sign,
  unwrapDataKey,
  unwrapIdentity,
  verify,
  wrapDataKey,
  wrapIdentity,
} from './crypto'

// Made by common/trust (PRINT_WEBCRYPTO_VECTORS=1 go test -run PrintWebCryptoVectors): the
// browser must open what Go wraps and check what Go signs, byte for byte.
const go = {
  dataKey: 'IiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiI=',
  deviceMessage:
    'cGl4ZWwtY2xvdWQgZGV2aWNlIHYxAHVzZXJfMQBicm93c2VyAFBob25lAHNlc3Npb24tMQAABAIX5hfwtkQ5KCePlpmeaaI6TywVK99tbN9m5bgCgtTtGUp968uXcS0t2jyoWqh2Wlb0X8dYWZZS8ol8ZTBuV5Q=',
  devicePrivate:
    'MIGHAgEAMBMGByqGSM49AgEGCCqGSM49AwEHBG0wawIBAQQgERERERERERERERERERERERERERERERERERERERERERGhRANCAAQCF+YX8LZEOSgnj5aZnmmiOk8sFSvfbWzfZuW4AoLU7RlKfevLl3EtLdo8qFqodlpW9F/HWFmWUvKJfGUwbleU',
  devicePublic: 'BAIX5hfwtkQ5KCePlpmeaaI6TywVK99tbN9m5bgCgtTtGUp968uXcS0t2jyoWqh2Wlb0X8dYWZZS8ol8ZTBuV5Q=',
  identityPublic: 'BAeSkJ5VFZUU7+SFGAQcnPrAG9qAX04ZTHqMKsYOu34vvSkhsYKTe2VECRoPlsFBmHdV29bWcSMRcnaFNc1WX90=',
  recoveryMessage: 'cGl4ZWwtY2xvdWQgcmVjb3ZlcnkgdjEAdXNlcl8xAAECAwBhYmM=',
  revokeMessage:
    'cGl4ZWwtY2xvdWQgcmV2b2tlIHYxAHVzZXJfMQBkZXYtMQAEB5KQnlUVlRTv5IUYBByc+sAb2oBfThlMeowqxg67fi+9KSGxgpN7ZUQJGg+WwUGYd1Xb1tZxIxFydoU1zVZf3Q==',
  signature: 'xFaxGxpWLaqsNWGHPIXGH4vvjTV2tH46VXKB79SAjTj/eysu1gmfFdEY9x+oIErcC/EdUMuVDfQLplIg1eSPcA==',
  wrapped:
    'BHEHQG/Pty5zBxs0iwF7CQn+twiOnf1WgEec9ul9mXQgk3AYtEF9v+mcvQ/fDuG3Uay5mxp+sPjSB2C5VgxUndjXpjqOxXGfAE1WZvLO0pQcjTtHu2GtziSb9AdEWYtcgtNiF4UApRTZgELHU199zfflbQdT319bVMpBxzo=',
}

describe('the browser keys match common/trust', () => {
  it('opens a data key Go wrapped', async () => {
    const device = await importDevicePrivateKey(fromBase64(go.devicePrivate))
    const dataKey = await unwrapDataKey(device, fromBase64(go.devicePublic), fromBase64(go.wrapped), 'user_1')
    expect(dataKey).toEqual(fromBase64(go.dataKey))
    await expect(unwrapDataKey(device, fromBase64(go.devicePublic), fromBase64(go.wrapped), 'user_2')).rejects.toThrow()
  })

  it('builds the device and revocation messages Go signs', () => {
    expect(deviceMessage('user_1', 'browser', 'Phone', 'session-1', fromBase64(go.devicePublic), '')).toEqual(
      fromBase64(go.deviceMessage),
    )
    expect(revokeMessage('user_1', 'dev-1', fromBase64(go.identityPublic))).toEqual(fromBase64(go.revokeMessage))
    expect(recoveryMessage('user_1', new Uint8Array([1, 2, 3]), 'abc')).toEqual(fromBase64(go.recoveryMessage))
  })

  it('checks an identity signature Go made, in the r‖s form', async () => {
    const message = fromBase64(go.deviceMessage)
    expect(await verify(fromBase64(go.identityPublic), message, fromBase64(go.signature))).toBe(true)
    expect(await verify(fromBase64(go.identityPublic), message.slice(1), fromBase64(go.signature))).toBe(false)
  })
})

describe('the browser keys', () => {
  it('wraps a data key for a device that alone opens it', async () => {
    const device = await newDeviceKey(false)
    const other = await newDeviceKey(false)
    const pub = await rawPublicKey(device.publicKey)
    const dataKey = newDataKey()
    const wrapped = await wrapDataKey(pub, dataKey, 'user_1')
    expect(await unwrapDataKey(device.privateKey, pub, wrapped, 'user_1')).toEqual(dataKey)
    await expect(unwrapDataKey(other.privateKey, pub, wrapped, 'user_1')).rejects.toThrow()
  })

  it('wraps the identity key for a device, which then signs with it', async () => {
    const identity = await newIdentityKey()
    const device = await newDeviceKey(false)
    const pub = await rawPublicKey(device.publicKey)
    const wrapped = await wrapIdentity(pub, identity.privateKey, 'user_1')
    const opened = await unwrapIdentity(device.privateKey, pub, wrapped, 'user_1')
    const message = deviceMessage('user_1', 'browser', 'Phone', '', pub, '')
    expect(await verify(await rawPublicKey(identity.publicKey), message, await sign(opened, message))).toBe(true)
  })

  it('seals a device private key under a secret that alone opens it', async () => {
    const device = await newDeviceKey(true)
    const pub = await rawPublicKey(device.publicKey)
    const secret = crypto.getRandomValues(new Uint8Array(32))
    const sealed = await sealPrivateKey(secret, device.privateKey, 'user_1')
    const opened = await openPrivateKey(secret, sealed, 'user_1')
    const dataKey = newDataKey()
    expect(await unwrapDataKey(opened, pub, await wrapDataKey(pub, dataKey, 'user_1'), 'user_1')).toEqual(dataKey)
    await expect(openPrivateKey(crypto.getRandomValues(new Uint8Array(32)), sealed, 'user_1')).rejects.toThrow()
  })
})
