import { GamificationState } from '@/types/gamification'
import { authFetch, AuthRequiredError, loadSession } from '@/utils/authApi'
import {
  evaluateStreak,
  loadGamificationFromStorage,
  saveGamificationToStorage,
} from '@/utils/gamification'

/**
 * XP earned in this browser that the account has not received yet.
 * XP is synced as a delta so XP earned on two devices adds up instead of overwriting.
 * The key is absent on browsers that used the app before accounts existed: then all local XP
 * counts as unsynced, so nobody loses XP on their first sync.
 */
export const UNSYNCED_XP_KEY = 'nihongo_sora_xp_unsynced'

function readUnsyncedXP(fallback: number): number {
  try {
    const raw = localStorage.getItem(UNSYNCED_XP_KEY)
    if (raw === null) return Math.max(0, fallback)
    return Math.max(0, Number(raw) || 0)
  } catch {
    return 0
  }
}

function writeUnsyncedXP(value: number): void {
  try {
    localStorage.setItem(UNSYNCED_XP_KEY, String(Math.max(0, value)))
  } catch {
    // ignore storage errors
  }
}

/**
 * Browsers that earned XP before accounts existed have no unsynced counter yet:
 * start it at their current XP so that XP reaches the account at the first login.
 * Call once on app start, before any XP is awarded.
 */
export function initUnsyncedXP(): void {
  if (typeof window === 'undefined') return
  try {
    if (localStorage.getItem(UNSYNCED_XP_KEY) === null) {
      writeUnsyncedXP(loadGamificationFromStorage().currentXP)
    }
  } catch {
    // ignore storage errors
  }
}

/** Record XP just earned locally so it is sent at the next sync. */
export function addUnsyncedXP(amount: number): void {
  if (typeof window === 'undefined' || amount <= 0) return
  writeUnsyncedXP(readUnsyncedXP(0) + amount)
}

interface ServerGamification {
  total_xp: number
  daily_streak: number
  last_active_date: string
}

/**
 * Send unsynced XP and this browser's streak to the account, then store the account's state.
 * includeLocal = false discards XP and streak left by a different account (never uploaded).
 */
export async function syncGamification(includeLocal: boolean): Promise<boolean> {
  if (typeof window === 'undefined') return false

  const local = loadGamificationFromStorage()
  const delta = includeLocal ? Math.min(readUnsyncedXP(local.currentXP), 100000) : 0
  if (!includeLocal) writeUnsyncedXP(0)

  let server: ServerGamification
  try {
    const res = await authFetch('/gamification/sync', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        xp_delta: delta,
        daily_streak: includeLocal ? local.dailyStreak : 0,
        last_active_date: includeLocal ? local.lastActiveDate ?? '' : '',
      }),
    })
    if (!res.ok) return false
    server = (await res.json())?.data
    if (!server) return false
  } catch (err) {
    if (!(err instanceof AuthRequiredError)) console.warn('Sinkronisasi XP gagal:', err)
    return false
  }

  // XP earned while the request was in flight stays unsynced and on top of the server total.
  const remaining = Math.max(0, readUnsyncedXP(0) - delta)
  writeUnsyncedXP(remaining)

  const lastActiveDate = server.last_active_date || null
  const totalXP = server.total_xp + remaining
  const next: GamificationState = {
    currentXP: totalXP,
    currentLevel: Math.floor(totalXP / 100) + 1,
    dailyStreak: evaluateStreak(lastActiveDate, server.daily_streak),
    lastActiveDate,
  }
  saveGamificationToStorage(next)
  return true
}

let pendingTimer: ReturnType<typeof setTimeout> | null = null

/** Debounced sync after earning XP (only when logged in). */
export function scheduleGamificationSync(delayMs = 1500): void {
  if (typeof window === 'undefined' || !loadSession()) return
  if (pendingTimer) clearTimeout(pendingTimer)
  pendingTimer = setTimeout(() => {
    pendingTimer = null
    syncGamification(true)
  }, delayMs)
}

/** On logout: remove the account's XP and streak from this browser (kept on the server). */
export function clearLocalGamification(): void {
  if (typeof window === 'undefined') return
  writeUnsyncedXP(0)
  saveGamificationToStorage({ currentXP: 0, currentLevel: 1, dailyStreak: 0, lastActiveDate: null })
}
