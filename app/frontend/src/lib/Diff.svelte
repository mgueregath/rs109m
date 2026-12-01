<script>
  import { t, i18n } from './i18n.svelte.js'
  import { intervalLabel, shipTypeLabel } from './constants.js'

  let { before = null, after = null, keys = [] } = $props()

  function show(k, f) {
    if (!f) return '—'
    const v = f[k]
    if (k === 'intervalSec') return intervalLabel(v)
    if (k === 'shipType') return shipTypeLabel(v, i18n.lang)
    if (v === '' || v === null || v === undefined) return '∅'
    return String(v)
  }
</script>

{#if keys.length}
  <div class="table-wrap">
    <table class="diff">
      <thead>
        <tr><th></th><th>{t('before')}</th><th>{t('after')}</th></tr>
      </thead>
      <tbody>
        {#each keys as k (k)}
          <tr>
            <td>{t('field_' + k)}</td>
            <td class="old mono">{show(k, before)}</td>
            <td class="new mono">{show(k, after)}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}
