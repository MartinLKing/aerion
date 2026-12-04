<script lang="ts">
  // Emailio addition: a warning strip above the calendar for accounts whose
  // sync is failing or that have changes not yet sent to the server. Stays
  // until the problem is gone. Data comes from the syncHealth store, which
  // CalendarSyncWatcher refreshes on every sync result.
  import { onMount } from 'svelte'
  import { _ } from 'svelte-i18n'
  import Icon from '@iconify/svelte'
  import { Button } from '$lib/components/ui/button'
  import { toasts } from '$lib/stores/toast'
  import { calendarSyncHealth, type SourceProblem } from '$extensions/calendar/frontend/stores/syncHealth.svelte'

  const MAX_TITLES = 3

  let busy = $state<string | null>(null)

  onMount(() => { void calendarSyncHealth.refresh() })

  function headline(p: SourceProblem): string {
    if (p.signIn) return $_('calendar.syncHealth.bannerSignIn', { values: { name: p.source.name } })
    if (p.error !== '') return $_('calendar.syncHealth.bannerError', { values: { name: p.source.name } })
    return ''
  }

  function unsentLine(p: SourceProblem): string {
    if (p.unsent.length === 0) return ''
    const titles = p.unsent.slice(0, MAX_TITLES).map((w) => w.summary || $_('calendar.syncHealth.untitled'))
    if (p.unsent.length > MAX_TITLES) titles.push(`+${p.unsent.length - MAX_TITLES}`)
    return $_('calendar.syncHealth.bannerUnsent', { values: { titles: titles.join(', ') } })
  }

  async function signInAgain(p: SourceProblem) {
    busy = p.source.id
    try {
      await calendarSyncHealth.reauthorize(p.source)
      toasts.success($_('calendar.syncHealth.reauthorized'))
    } catch (err) {
      toasts.error($_('calendar.syncHealth.reauthFailed', {
        values: { message: (err as Error)?.message ?? String(err) },
      }))
    } finally {
      busy = null
    }
  }
</script>

{#each calendarSyncHealth.problems as p (p.source.id)}
  <div class="flex items-center gap-3 px-4 py-2 border-b border-border bg-amber-500/10 text-sm">
    <Icon icon="mdi:alert" class="w-4 h-4 shrink-0 text-amber-600 dark:text-amber-400" />
    <div class="flex-1 min-w-0">
      {#if headline(p)}
        <div class="truncate" title={p.error}>{headline(p)}</div>
      {/if}
      {#if unsentLine(p)}
        <div class="truncate text-xs text-muted-foreground">{unsentLine(p)}</div>
      {/if}
    </div>
    {#if p.signIn}
      <Button size="sm" variant="outline" class="h-7 shrink-0" disabled={busy !== null} onclick={() => signInAgain(p)}>
        <Icon icon={p.source.type === 'microsoft' ? 'mdi:microsoft' : 'mdi:google'} class="w-4 h-4 mr-1.5" />
        {$_('calendar.syncHealth.reauthorize')}
      </Button>
    {:else}
      <Button size="sm" variant="outline" class="h-7 shrink-0" onclick={() => calendarSyncHealth.syncInBackground(p.source.id)}>
        <Icon icon="mdi:sync" class="w-4 h-4 mr-1.5" />
        {$_('calendar.syncHealth.retry')}
      </Button>
    {/if}
  </div>
{/each}
