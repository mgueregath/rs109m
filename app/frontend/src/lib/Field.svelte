<script>
  import { t } from './i18n.svelte.js'

  let { label, id, hint = '', error = '', modified = false, children } = $props()
</script>

<div class="field">
  <label for={id}>
    {label}
    {#if modified}<span class="mod-dot">{t('modified')}</span>{/if}
  </label>
  {@render children?.()}
  {#if error}
    <span class="err">{error}</span>
  {:else if hint}
    <span class="hint">{hint}</span>
  {/if}
</div>
