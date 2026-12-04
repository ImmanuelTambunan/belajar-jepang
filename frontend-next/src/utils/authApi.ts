import { API_BASE_URL } from '@/config/api'

export const AUTH_STORAGE_KEY = 'nihongo_sora_auth'
export const AUTH_CHANGED_EVENT = 'nihongo_sora_auth_changed'

export interface AuthUser {
  id: number
  name: string
  email: string
  created_at?: string
}

export interface AuthSession {
  token: string
  expires_at: string
  user: AuthUser
}

/** Thrown when a personal endpoint is called while nobody is logged in. */
export class AuthRequiredError extends Error {
  constructor() {
    super('Login diperlukan untuk menyinkronkan data ke server')
    this.name = 'AuthRequiredError'
  }
}

export function loadSession(): AuthSession | null {
  if (typeof window === 'undefined') return null
  try {
    const raw = localStorage.getItem(AUTH_STORAGE_KEY)
    if (!raw) return null
    const session = JSON.parse(raw) as AuthSession
    if (!session?.token || !session.user) return null
    if (session.expires_at && new Date(session.expires_at).getTime() <= Date.now()) {
      localStorage.removeItem(AUTH_STORAGE_KEY)
      return null
    }
    return session
  } catch {
    return null
  }
}

export function saveSession(session: AuthSession | null): void {
  if (typeof window === 'undefined') return
  try {
    if (session) {
      localStorage.setItem(AUTH_STORAGE_KEY, JSON.stringify(session))
    } else {
      localStorage.removeItem(AUTH_STORAGE_KEY)
    }
  } catch {
    // ignore storage errors (private mode, quota)
  }
  window.dispatchEvent(new Event(AUTH_CHANGED_EVENT))
}

/**
 * fetch() for personal endpoints (progress, exam, analytics, reset).
 * Adds the login token; throws AuthRequiredError when logged out so callers fall back to
 * offline/local mode. A 401 from the server (expired or revoked token) clears the session.
 */
export async function authFetch(path: string, init: RequestInit = {}): Promise<Response> {
  const session = loadSession()
  if (!session) throw new AuthRequiredError()

  const headers = new Headers(init.headers)
  headers.set('Authorization', `Bearer ${session.token}`)

  const res = await fetch(`${API_BASE_URL}${path}`, { ...init, headers })
  if (res.status === 401) {
    saveSession(null)
  }
  return res
}

async function postAuth(path: string, body: Record<string, string>): Promise<AuthSession> {
  const res = await fetch(`${API_BASE_URL}${path}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })
  const json = await res.json().catch(() => ({}))
  if (!res.ok || !json?.data?.token) {
    throw new Error(json?.message || `Permintaan gagal (HTTP ${res.status})`)
  }
  return json.data as AuthSession
}

export function loginRequest(email: string, password: string): Promise<AuthSession> {
  return postAuth('/auth/login', { email, password })
}

export function registerRequest(name: string, email: string, password: string): Promise<AuthSession> {
  return postAuth('/auth/register', { name, email, password })
}

/** Returns the current user, null when the token was rejected, or undefined if the server is unreachable. */
export async function fetchMe(): Promise<AuthUser | null | undefined> {
  try {
    const res = await authFetch('/auth/me')
    if (res.status === 401) return null
    if (!res.ok) return undefined
    const json = await res.json()
    return (json?.data as AuthUser) ?? undefined
  } catch (err) {
    if (err instanceof AuthRequiredError) return null
    return undefined
  }
}
