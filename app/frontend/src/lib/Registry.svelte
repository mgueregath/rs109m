<script>
  import Diff from './Diff.svelte'
  import { app, deleteEntry, exportCsv, loadHistory, saveNote, toast } from './store.svelte.js'
  import { t } from './i18n.svelte.js'

  let view = $state('devices') // devices | history
  let filter = $state('all') // all | ok | failed
  let query = $state('')
  let open = $state('') // expanded entry id
  let confirmDelete = $state('')

  const fmt = (iso) => {
    const d = new Date(iso)
    return d.toLocaleString(undefined, { dateStyle: 'short', timeStyle: 'short' })
  }
  const fieldsOf = (e) => e.after ?? e.before
  const fwLabel = (h) => (h === '0x28' ? t('fwNew') : h === '0x59' ? t('fwOld') : h || '—')

  const entries = $derived(
    app.history.filter((e) => {
      if (filter === 'ok' && !e.ok) return false
      if (filter === 'failed' && e.ok) return false
      if (!query.trim()) return true
      const q = query.trim().toLowerCase()
      const f = fieldsOf(e)
      return (
        (f?.name ?? '').toLowerCase().includes(q) ||
        String(f?.mmsi ?? '').includes(q) ||
        (e.note ?? '').toLowerCase().includes(q)
      )
    }),
  )

  /** One row per MMSI: latest successful write wins. */
  const devices = $derived.by(() => {
    const map = new Map()
    for (const e of entries) {
      const f = fieldsOf(e)
      if (!f) continue
      const key = f.mmsi
      const d = map.get(key)
      if (!d) map.set(key, { mmsi: key, last: e, ok: e.ok ? e : null, count: 1 })
      else {
        d.count++
        if (e.ok && !d.ok) d.ok = e
      }
    }
    return [...map.values()]
  })

  async function doExport() {
    try {
      const p = await exportCsv()
      if (p) toast(t('regExported', p))
    } catch (e) {
      toast(String(e))
    }
  }

  async function remove(id) {
    if (confirmDelete !== id) {
      confirmDelete = id
      return
    }
    confirmDelete = ''
    await deleteEntry(id)
  }
</script>

<div class="reg">
  <div class="toolbar">
    <div class="seg">
      <button aria-pressed={view === 'devices'} onclick={() => (view = 'devices')}>{t('regDevices')}</button>
      <button aria-pressed={view === 'history'} onclick={() => (view = 'history')}>{t('regHistory')}</button>
    </div>
    <input type="text" placeholder={t('regSearch')} bind:value={query} />
    {#if view === 'history'}
      <div class="seg">
        <button aria-pressed={filter === 'all'} onclick={() => (filter = 'all')}>{t('regAll')}</button>
        <button aria-pressed={filter === 'ok'} onclick={() => (filter = 'ok')}>{t('regOk')}</button>
        <button aria-pressed={filter === 'failed'} onclick={() => (filter = 'failed')}>{t('regFailed')}</button>
      </div>
    {/if}
    <span class="spacer"></span>
    <span class="hint">{view === 'devices' ? t('regDevicesCount', devices.length) : t('regEntriesCount', entries.length)}</span>
    <button class="btn" onclick={doExport} disabled={app.history.length === 0}>⬇ {t('regExport')}</button>
  </div>

  {#if app.history.length === 0}
    <div class="empty"><div class="big">📒</div>{t('regEmpty')}</div>
  {:else if entries.length === 0}
    <div class="empty">{t('regNoMatch')}</div>
  {:else if view === 'devices'}
    <div class="table-wrap" style="flex:1">
      <table>
        <thead>
          <tr><th>{t('colName')}</th><th>{t('colMmsi')}</th><th>{t('colLast')}</th><th>{t('colFirmware')}</th><th>{t('colOps')}</th></tr>
        </thead>
        <tbody>
          {#each devices as d (d.mmsi)}
            {@const f = fieldsOf(d.ok ?? d.last)}
            <tr>
              <td class="mono"><b>{f.name}</b></td>
              <td class="mono">{f.mmsi}</td>
              <td>{fmt((d.ok ?? d.last).time)}{#if !d.ok} <span class="badge danger">{t('failed')}</span>{/if}</td>
              <td><span class="badge accent">{fwLabel((d.ok ?? d.last).header)}</span></td>
              <td>{d.count}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {:else}
    <div class="table-wrap" style="flex:1">
      <table>
        <thead>
          <tr>
            <th>{t('colTime')}</th><th>{t('colName')}</th><th>{t('colMmsi')}</th><th>{t('colChanged')}</th>
            <th>{t('colFirmware')}</th><th>{t('colStatus')}</th><th>{t('colNote')}</th><th></th>
          </tr>
        </thead>
        <tbody>
          {#each entries as e (e.id)}
            {@const f = fieldsOf(e)}
            <tr class="clickable" onclick={() => (open = open === e.id ? '' : e.id)}>
              <td>{fmt(e.time)}</td>
              <td class="mono"><b>{f?.name ?? '—'}</b></td>
              <td class="mono">{f?.mmsi ?? '—'}</td>
              <td>
                <div class="chips">
                  {#each e.changed ?? [] as k (k)}<span class="badge">{t('field_' + k)}</span>{/each}
                </div>
              </td>
              <td><span class="badge accent">{fwLabel(e.header)}</span></td>
              <td>
                {#if !e.ok}<span class="badge danger">{t('failed')}</span>
                {:else if e.verified}<span class="badge ok">✓ {t('verified')}</span>
                {:else}<span class="badge warn">{t('notVerified')}</span>{/if}
              </td>
              <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
              <td onclick={(ev) => ev.stopPropagation()}>
                <input class="note-input" type="text" placeholder={t('notePlaceholder')} value={e.note ?? ''}
                  onchange={(ev) => saveNote(e.id, ev.target.value)} />
              </td>
              <td style="white-space:nowrap" onclick={(ev) => ev.stopPropagation()}>
                <button class="btn sm {confirmDelete === e.id ? 'danger' : 'ghost'}" onclick={() => remove(e.id)}>
                  {confirmDelete === e.id ? t('deleteConfirm') : '🗑'}
                </button>
              </td>
            </tr>
            {#if open === e.id}
              <tr>
                <td colspan="8" style="background:var(--surface-2)">
                  {#if e.error}<p class="err" style="margin-bottom:8px">{e.error}</p>{/if}
                  <Diff before={e.before} after={e.after} keys={e.changed ?? []} />
                  <p class="hint" style="margin-top:8px">{e.port}</p>
                </td>
              </tr>
            {/if}
          {/each}
        </tbody>
      </table>
    </div>
  {/if}

  <div class="footer-info">{t('dataFile')}: <span class="mono">{app.info.registry ?? ''}</span></div>
</div>
