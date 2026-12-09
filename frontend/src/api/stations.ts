import { request } from './client'

// A station comes from the account page and waits for the owner to accept it.
export const stationsApi = {
  // expiresAt comes as Unix seconds, an int64 that the gateway writes as a string.
  createInstallCode: async () => {
    const res = await request<{ code: string; expiresAt: string }>('/stations/install-code', {
      method: 'POST',
      body: {},
    })
    return { code: res.code, expiresAt: new Date(Number(res.expiresAt) * 1000).toISOString() }
  },
}

// Files Caddy serves from /download. publish.sh puts them there.
export const stationBinaryUrl = '/download/pixel-cloud-station'
export const tvApkUrl = '/download/pixelcloud-tv.apk'
export const tvApkMetaUrl = '/download/pixelcloud-tv.json'
