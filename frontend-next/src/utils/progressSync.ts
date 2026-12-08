import { UserProgress } from '@/types/progress'
import { authFetch, AuthRequiredError } from '@/utils/authApi'
import { clearLocalGamification, syncGamification } from '@/utils/gamificationSync'

/**
 * All learning progress lives in one localStorage map keyed by a "local id":
 *   1 ... 1999  -> kana character id (same as the server)
 *   2000 + id   -> Kanji N5 id
 *   3000 + id   -> workplace vocabulary id
 * This module converts between that map and the server's typed items, and keeps them in sync.
 */
export const PROGRESS_STORAGE_KEY = 'nihongo_sora_character_progress'
export const PROGRESS_UPDATED_EVENT = 'nihongo_sora_progress_updated'
/** Account id whose progress is currently in localStorage (absent = guest data). */
export const PROGRESS_OWNER_KEY = 'nihongo_sora_progress_owner'
const EXAM_HISTORY_KEY = 'nihongo_sora_exam_history'

export const KANJI_ID_OFFSET = 2000
export const VOCAB_ID_OFFSET = 3000

export type ProgressItemType = 'kana' | 'kanji' | 'vocab'

export interface ServerProgressItem {
  item_type: ProgressItemType
  item_id: number
  status: 'learning' | 'memorized'
  review_count: number
  accuracy_score?: number | null
  last_practiced_at?: string | null
}

export function toServerRef(localId: number): { item_type: ProgressItemType; item_id: number } {
  if (localId >= VOCAB_ID_OFFSET) return { item_type: 'vocab', item_id: localId - VOCAB_ID_OFFSET }
  if (localId >= KANJI_ID_OFFSET) return { item_type: 'kanji', item_id: localId - KANJI_ID_OFFSET }
  return { item_type: 'kana', item_id: localId }
}

export function toLocalId(item: { item_type: ProgressItemType; item_id: number }): number {
  if (item.item_type === 'vocab') return VOCAB_ID_OFFSET + item.item_id
  if (item.item_type === 'kanji') return KANJI_ID_OFFSET + item.item_id
  return item.item_id
}

export function readLocalProgress(): Record<number, UserProgress> {
  if (typeof window === 'undefined') return {}
  try {
    const raw = localStorage.getItem(PROGRESS_STORAGE_KEY)
    return raw ? (JSON.parse(raw) as Record<number, UserProgress>) : {}
  } catch {
    return {}
  }
}

export function writeLocalProgress(map: Record<number, UserProgress>): void {
  if (typeof window === 'undefined') return
  try {
    localStorage.setItem(PROGRESS_STORAGE_KEY, JSON.stringify(map))
  } catch {
    // ignore storage errors
  }
  window.dispatchEvent(new Event(PROGRESS_UPDATED_EVENT))
}

/** Send one practice action to the server. Silently skipped when logged out or offline. */
export async function pushProgressUpdate(
  localId: number,
  update: { status?: 'learning' | 'memorized'; increment_review?: boolean; accuracy_score?: number }
): Promise<void> {
  try {
    await authFetch('/progress/update', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ...toServerRef(localId), ...update }),
    })
  } catch {
    // Not logged in or offline: progress stays in localStorage and is synced at next login.
  }
}

/**
 * Merge this browser's progress with the account and store the merged result locally.
 * Guest data (no owner) or the same account's data is uploaded; progress left behind by a
 * different account is never uploaded, only replaced by this account's data.
 * Returns false when the server could not be reached (local data is left untouched).
 */
export async function syncProgressWithAccount(userId: number): Promise<boolean> {
  if (typeof window === 'undefined') return false

  const owner = localStorage.getItem(PROGRESS_OWNER_KEY)
  const mine = owner === null || owner === String(userId)
  const local = mine ? readLocalProgress() : {}

  const items: ServerProgressItem[] = Object.entries(local)
    .map(([key, p]) => {
      const localId = Number(p?.character_id ?? key)
      if (!Number.isFinite(localId) || localId <= 0 || !p) return null
      return {
        ...toServerRef(localId),
        status: p.status === 'memorized' ? 'memorized' : 'learning',
        review_count: Math.max(0, Number(p.review_count) || 0),
        accuracy_score: typeof p.accuracy_score === 'number' ? p.accuracy_score : null,
        last_practiced_at: p.last_practiced_at ?? null,
      } as ServerProgressItem
    })
    .filter((x): x is ServerProgressItem => x !== null)

  let merged: ServerProgressItem[]
  try {
    const res = await authFetch('/progress/sync', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ items }),
    })
    if (!res.ok) return false
    const json = await res.json()
    merged = Array.isArray(json?.data) ? json.data : []
  } catch (err) {
    if (!(err instanceof AuthRequiredError)) console.warn('Sinkronisasi progres gagal:', err)
    return false
  }

  const next: Record<number, UserProgress> = {}
  for (const item of merged) {
    const localId = toLocalId(item)
    next[localId] = {
      character_id: localId,
      status: item.status,
      review_count: item.review_count,
      accuracy_score: item.accuracy_score ?? null,
      // The server does not store the letter grade; keep it if the score did not change.
      accuracy_grade:
        local[localId]?.accuracy_score === item.accuracy_score ? local[localId]?.accuracy_grade ?? null : null,
      last_practiced_at: item.last_practiced_at ?? null,
    }
  }

  // XP and streak: upload this browser's (if it is ours) and take the account's total.
  await syncGamification(mine)

  // Keep the previous owner's exam history away from this account too.
  if (!mine) {
    try {
      localStorage.removeItem(EXAM_HISTORY_KEY)
    } catch {
      // ignore
    }
  }
  try {
    localStorage.setItem(PROGRESS_OWNER_KEY, String(userId))
  } catch {
    // ignore
  }
  writeLocalProgress(next)
  return true
}

/** On logout: remove the account's progress from this browser (it stays safe on the server). */
export function clearLocalAccountProgress(): void {
  if (typeof window === 'undefined') return
  try {
    localStorage.removeItem(PROGRESS_STORAGE_KEY)
    localStorage.removeItem(EXAM_HISTORY_KEY)
    localStorage.removeItem(PROGRESS_OWNER_KEY)
  } catch {
    // ignore
  }
  clearLocalGamification()
  window.dispatchEvent(new Event(PROGRESS_UPDATED_EVENT))
}
