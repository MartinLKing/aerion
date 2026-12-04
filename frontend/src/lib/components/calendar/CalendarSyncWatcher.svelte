<script lang="ts">
  // Calendar sync warnings (Emailio addition). Always mounted, so the user
  // hears about a calendar that stopped syncing, or an event that was saved
  // in Emailio but not sent to Google, wherever they are in the app. Each
  // problem is announced once until it clears; the calendar view's banner
  // (SyncHealthBanner) keeps showing it.
  //
  // Asking the calendar for its status also starts its background sync,
  // which upstream only started once the Calendar view was opened.
  import { onMount, onDestroy } from 'svelte'
  import { _ } from '$lib/i18n'
  import { toasts, type ToastAction } from '$lib/stores/toast'
  import { setActiveExtension } from '$lib/stores/uiState.svelte'
  import {
    calendarSyncHealth,
    type SourceProblem,
  } from '$extensions/calendar/frontend/stores/syncHealth.svelte'
  // @ts-ignore - wailsjs path
  import { EventsOn } from '../../../../wailsjs/runtime/runtime'

  const STARTUP_DELAY_MS = 8000
  const TOAST_MS = 20000

  // sourceId → the kind of problem already announced ('signin' | 'error').
  const announced = new Map<string, string>()
  const unsubs: Array<() => void> = []
  let startupTimer: ReturnType<typeof setTimeout> | undefined

  async function signInAgain(p: SourceProblem) {
    try {
      await calendarSyncHealth.reauthorize(p.source)
      announced.delete(p.source.id)
      toasts.success($_('calendar.syncHealth.reauthorized'))
    } catch (err) {
      toasts.error($_('calendar.syncHealth.reauthFailed', {
        values: { message: (err as Error)?.message ?? String(err) },
      }))
    }
  }

  function showWarning(message: string, p: SourceProblem | undefined, sourceId: string) {
    let id = ''
    const actions: ToastAction[] = []
    if (p?.signIn) {
      actions.push({
        label: $_('calendar.syncHealth.reauthorize'),
        onClick: () => { toasts.remove(id); void signInAgain(p) },
      })
    } else {
      actions.push({
        label: $_('calendar.syncHealth.retry'),
        onClick: () => { toasts.remove(id); calendarSyncHealth.syncInBackground(sourceId) },
      })
    }
    actions.push({
      label: $_('calendar.syncHealth.openCalendar'),
      onClick: () => { toasts.remove(id); setActiveExtension('calendar') },
    })
    id = toasts.add({ message, type: 'warning', duration: TOAST_MS, actions })
  }

  // Announces sources whose sync is failing, once per kind of problem.
  async function checkSyncErrors() {
    await calendarSyncHealth.refresh()
    const failing = new Set<string>()
    for (const p of calendarSyncHealth.problems) {
      if (p.error === '') continue
      failing.add(p.source.id)
      const kind = p.signIn ? 'signin' : 'error'
      if (announced.get(p.source.id) === kind) continue
      announced.set(p.source.id, kind)
      const message = p.signIn
        ? $_('calendar.syncHealth.signInToast', { values: { name: p.source.name } })
        : $_('calendar.syncHealth.errorToast', { values: { name: p.source.name, error: shorten(p.error) } })
      showWarning(message, p, p.source.id)
    }
    for (const id of [...announced.keys()]) {
      if (!failing.has(id)) announced.delete(id)
    }
  }

  // An event was saved in Emailio but the server didn't take it.
  async function onWriteQueued(d: { sourceId?: string }) {
    const sourceId = d?.sourceId ?? ''
    await calendarSyncHealth.refresh()
    const p = calendarSyncHealth.problems.find((x) => x.source.id === sourceId)
    const source = p?.source ?? calendarSyncHealth.sources.find((s) => s.id === sourceId)
    const newest = p?.unsent[p.unsent.length - 1]
    const values = {
      title: newest?.summary || $_('calendar.syncHealth.untitled'),
      name: source?.name ?? '',
    }
    const message = p?.signIn
      ? $_('calendar.syncHealth.queuedToastSignIn', { values })
      : $_('calendar.syncHealth.queuedToast', { values })
    if (p?.signIn) announced.set(sourceId, 'signin')
    showWarning(message, p, sourceId)
    // Find out why: a sync records the reason on the source and, if it's
    // a sign-in problem, announces it with a "Sign in again" button.
    if (sourceId && !p?.signIn) calendarSyncHealth.syncInBackground(sourceId)
  }

  function shorten(text: string): string {
    const first = text.split('; ')[0]
    return first.length > 160 ? first.slice(0, 157) + '…' : first
  }

  onMount(() => {
    unsubs.push(EventsOn('calendar:source-error', () => { void checkSyncErrors() }))
    unsubs.push(EventsOn('calendar:sync-complete', () => { void checkSyncErrors() }))
    unsubs.push(EventsOn('calendar:write-queued', (d: { sourceId?: string }) => { void onWriteQueued(d) }))
    startupTimer = setTimeout(() => { void checkSyncErrors() }, STARTUP_DELAY_MS)
  })

  onDestroy(() => {
    if (startupTimer) clearTimeout(startupTimer)
    for (const off of unsubs) off()
  })
</script>
