// Errors of grpc-gateway routes come in snake_case, unlike the bodies of successful calls.
interface ErrorBody {
  code?: number
  service?: string
  service_code?: string
  message?: string
  fields?: Record<string, string>
}

export class ApiError extends Error {
  readonly status: number
  readonly serviceCode: string
  readonly fields: Record<string, string>

  constructor(status: number, body: ErrorBody) {
    super(body.message || `request failed with status ${status}`)
    this.name = 'ApiError'
    this.status = status
    this.serviceCode = body.service_code ?? ''
    this.fields = body.fields ?? {}
  }
}

const hasStatus = (err: unknown, status: number) => err instanceof ApiError && err.status === status

export const isUnauthenticated = (err: unknown) => hasStatus(err, 401)

// A 401 has already been through a refresh and a 404 means the resource is missing; asking again does not help.
export const shouldRetryQuery = (count: number, err: unknown) =>
  !isUnauthenticated(err) && !hasStatus(err, 404) && count < 2

type Init = Omit<RequestInit, 'body'> & { body?: unknown }

async function send(path: string, init: Init): Promise<Response> {
  const { body, headers, ...rest } = init
  return fetch(path, {
    ...rest,
    credentials: 'include',
    headers: body === undefined ? headers : { 'Content-Type': 'application/json', ...headers },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
}

async function parse<T>(res: Response): Promise<T> {
  const text = await res.text()
  const data: unknown = text ? JSON.parse(text) : {}
  if (!res.ok) {
    throw new ApiError(res.status, typeof data === 'object' && data ? (data as ErrorBody) : {})
  }
  return data as T
}

// One refresh at a time: requests that fail together wait for the same one.
let refreshing: Promise<boolean> | null = null

export function refreshSession(): Promise<boolean> {
  refreshing ??= send('/auth/refresh-token', { method: 'POST', body: {} })
    .then((res) => res.ok)
    .catch(() => false)
    .finally(() => {
      refreshing = null
    })
  return refreshing
}

// Paths that must not trigger a refresh: they are the login itself or the refresh.
const noRefresh = new Set(['/auth/login', '/auth/register', '/auth/refresh-token', '/auth/logout'])

// request sends a JSON request to the gateway with the session cookies. An expired access
// token is refreshed once and the request repeated.
export async function request<T>(path: string, init: Init = {}): Promise<T> {
  const res = await send(path, init)
  const pathname = path.split('?')[0] ?? path
  if (res.status === 401 && !noRefresh.has(pathname) && (await refreshSession())) {
    return parse<T>(await send(path, init))
  }
  return parse<T>(res)
}
