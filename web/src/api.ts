// api.ts: the only file that talks to the Go API.
// Every function returns typed data, so TypeScript can check that the pages
// use the same field names the API sends.

// ---- The shapes of the JSON the API returns ----

export type Property = { id: string; name: string }
export type Room = { id: string; name: string }
export type Reading = { time: string; temperature_c: number; humidity_rh: number }
// One hour's average, for the 7-day chart. count = how many readings were averaged.
export type HourlyReading = { hour: string; temperature_c: number; humidity_rh: number; count: number }
export type RiskLevel = 'low' | 'medium' | 'high'

export type Risk = {
  room_id: string
  reading: Reading
  age_seconds: number
  stale: boolean
  level: RiskLevel
  dew_point_c: number
  surface_margin_c: number
  reasons: string[]
  disclaimer: string
}

export type Alert = {
  id: string
  room_id: string
  room_name: string
  property_name: string
  level: string
  started_at: string
  ended_at: string | null
  open: boolean
  reason: string
}

// An error that remembers the HTTP status, so pages can tell
// "wrong password" (401) apart from "no such room" (404).
export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

// ---- Where the login token is kept ----

const TOKEN_KEY = 'mould-risk-token'

// sessionStorage survives a page refresh but is cleared when the tab closes.
// Trade-off: a malicious script injected into the page (XSS) could read it.
// React escapes everything we display and the token expires after 1 hour;
// moving it to an HttpOnly cookie is Iteration 3 hardening.
export const tokenStore = {
  get: () => sessionStorage.getItem(TOKEN_KEY),
  set: (token: string) => sessionStorage.setItem(TOKEN_KEY, token),
  clear: () => sessionStorage.removeItem(TOKEN_KEY),
}
// The app registers a function here to be told when the token stops working.
let onUnauthorised: () => void = () => {}
export function setUnauthorisedHandler(fn: () => void) {
  onUnauthorised = fn
}

// ---- One function that every request goes through ----

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers)
  const token = tokenStore.get()
  if (token) headers.set('Authorization', `Bearer ${token}`)
  if (init.body) headers.set('Content-Type', 'application/json')

  const res = await fetch(path, { ...init, headers })

  if (!res.ok) {
    // A 401 on anything except login means the token is missing or expired.
    if (res.status === 401 && path !== '/v1/auth/login') {
        tokenStore.clear()
        onUnauthorised()
    }
    let message = `Request failed (${res.status})`
    try {
      const body = await res.json()
      if (body?.error) message = body.error
    } catch {
      // the body was not JSON; keep the generic message
    }
    throw new ApiError(res.status, message)
  }
  return res.json() as Promise<T>
}

// ---- The API, one function per endpoint ----

export const api = {
  login: (email: string, password: string) =>
    request<{ token: string; expires_at: string }>('/v1/auth/login', {
      method: 'POST',
      body: JSON.stringify({ email, password }),
    }),
  properties: () => request<Property[]>('/v1/properties'),
  rooms: (propertyId: string) => request<Room[]>(`/v1/properties/${propertyId}/rooms`),
  risk: (roomId: string) => request<Risk>(`/v1/rooms/${roomId}/risk`),
  readings: (roomId: string, hours = 24) => request<Reading[]>(`/v1/rooms/${roomId}/readings?hours=${hours}`),
  hourly: (roomId: string, days = 7) => request<HourlyReading[]>(`/v1/rooms/${roomId}/readings/hourly?days=${days}`),
  alerts: (state: 'open' | 'all' = 'open') => request<Alert[]>(`/v1/alerts?state=${state}`),
}