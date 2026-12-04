// Emailio addition: which calendar accounts have stopped syncing, and which
// changes haven't reached their server yet. Fed by CalendarSyncWatcher (always
// mounted in App.svelte) and shown by SyncHealthBanner in the calendar view.
//
// Upstream only shows a source's last error inside Calendar settings, so an
// expired Google sign-in went unnoticed and new events stayed in Emailio only.

// @ts-ignore - wailsjs bindings
import {
  Calendar_ListSources,
  Calendar_ListPendingWrites,
  Calendar_SyncSource,
  Calendar_GrantCalendarAccess,
  GetAccounts,
} from '$wailsjs/go/app/App.js'
// @ts-ignore - wailsjs bindings
import type { backend } from '$wailsjs/go/models'

type Source = backend.Source
type PendingWrite = backend.PendingWrite

export interface SourceProblem {
  source: Source
  /** The account's sign-in expired or was revoked; signing in again fixes it. */
  signIn: boolean
  /** The source's last sync failed (message from the server or network). */
  error: string
  /** Changes made in Emailio that the server hasn't received yet. */
  unsent: PendingWrite[]
}

let sources = $state<Source[]>([])
let pending = $state<PendingWrite[]>([])
let emailByAccountId = $state<Record<string, string>>({})

const SIGN_IN_PATTERN = /invalid_grant|token refresh failed|token has been expired|expired or revoked|unauthori[sz]ed|\b401\b|reauthori|consent|no token/i

/** True when the error means the account has to be signed in again. */
export function isSignInError(message: string | undefined | null): boolean {
  return !!message && SIGN_IN_PATTERN.test(message)
}

function isOAuth(src: Source): boolean {
  return src.type === 'google' || src.type === 'microsoft'
}

const problems = $derived.by<SourceProblem[]>(() => {
  const out: SourceProblem[] = []
  for (const src of sources) {
    if (!src.enabled) continue
    const unsent = pending.filter((w) => w.sourceId === src.id)
    const error = src.lastError ?? ''
    if (error === '' && unsent.length === 0) continue
    const signIn = isOAuth(src) && (isSignInError(error) || unsent.some((w) => isSignInError(w.lastError)))
    out.push({ source: src, signIn, error, unsent })
  }
  return out
})

let refreshing: Promise<void> | null = null

/** Reloads sources and the unsent queue. Concurrent calls share one load. */
function refresh(): Promise<void> {
  if (refreshing) return refreshing
  refreshing = (async () => {
    try {
      const [srcs, writes] = await Promise.all([
        Calendar_ListSources(),
        Calendar_ListPendingWrites(),
      ])
      sources = srcs || []
      pending = writes || []
    } catch (err) {
      console.warn('calendar sync status: refresh failed', err)
    } finally {
      refreshing = null
    }
  })()
  return refreshing
}

async function accountEmail(accountId: string): Promise<string> {
  if (!emailByAccountId[accountId]) {
    const map: Record<string, string> = {}
    for (const a of (await GetAccounts()) || []) map[a.id] = a.email
    emailByAccountId = map
  }
  return emailByAccountId[accountId] ?? ''
}

/** Syncs the source in the background; the result arrives as Wails events. */
function syncInBackground(sourceId: string) {
  Calendar_SyncSource(sourceId).catch(() => {
    // The error is recorded on the source and published as
    // calendar:source-error, which refreshes this store.
  })
}

/**
 * Opens the provider's sign-in for the source's account, then syncs, which
 * also sends the changes that were waiting. Throws if sign-in fails.
 */
async function reauthorize(src: Source): Promise<void> {
  if (!isOAuth(src) || !src.accountId) throw new Error('This calendar does not use a sign-in.')
  const email = await accountEmail(src.accountId)
  await Calendar_GrantCalendarAccess(src.type, src.accountId, email)
  syncInBackground(src.id)
}

export const calendarSyncHealth = {
  get problems() { return problems },
  get sources() { return sources },
  refresh,
  reauthorize,
  syncInBackground,
}
