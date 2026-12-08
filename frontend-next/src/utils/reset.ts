import { AuthRequiredError, authFetch } from '@/utils/authApi'

/**
 * Reset the learner's data: their own records on the server (only when logged in)
 * plus everything stored in this browser.
 */
export async function performFullReset(): Promise<{ success: boolean; message: string }> {
  let backendSuccess = false
  let backendMessage = ''

  // 1. Call Backend API endpoint (requires login; only deletes this account's data)
  try {
    const res = await authFetch('/progress/reset', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
      },
    })

    if (res.ok) {
      const data = await res.json()
      backendSuccess = true
      backendMessage = data.message || 'Seluruh riwayat dan progres akun ini berhasil direset'
    } else if (res.status !== 401) {
      // Fallback endpoint DELETE /analytics/reset
      const fallbackRes = await authFetch('/analytics/reset', {
        method: 'DELETE',
      })
      if (fallbackRes.ok) {
        backendSuccess = true
      }
    }
  } catch (err) {
    if (!(err instanceof AuthRequiredError)) {
      console.warn('Backend reset call encountered network issue, proceeding with local reset:', err)
    }
  }

  // 2. Clear all learning, progress, exam, and gamification LocalStorage keys
  if (typeof window !== 'undefined') {
    const keysToRemove = [
      'nihongo_sora_character_progress',
      'nihongo_sora_exam_history',
      'nihongo_sora_gamification',
      'nihongo_sora_xp',
      'nihongo_sora_streak',
      'nihongo_sora_srs_reviews',
      'nihongo_sora_xp_unsynced',
    ]

    keysToRemove.forEach((key) => {
      try {
        localStorage.removeItem(key)
      } catch {
        // ignore
      }
    })

    // Also reset gamification key to default initial state so any reader doesn't encounter null
    try {
      localStorage.setItem(
        'nihongo_sora_gamification',
        JSON.stringify({
          currentXP: 0,
          currentLevel: 1,
          dailyStreak: 0,
          lastActiveDate: null,
        })
      )
    } catch {
      // ignore
    }

    // 3. Broadcast update events to all open components and tabs
    window.dispatchEvent(new Event('nihongo_sora_progress_updated'))
    window.dispatchEvent(new Event('nihongo_sora_gamification_updated'))
    window.dispatchEvent(new Event('storage'))
  }

  return {
    success: true,
    message: backendSuccess && backendMessage
      ? backendMessage
      : backendSuccess
      ? 'Semua data belajar dan riwayat database berhasil direset!'
      : 'Data belajar di perangkat ini berhasil direset (data di server tidak diubah karena belum login).',
  }
}
