<script>
  import { onMount } from 'svelte'
  import ConfigForm from './lib/ConfigForm.svelte'
  import JobDialog from './lib/JobDialog.svelte'
  import PortPanel from './lib/PortPanel.svelte'
  import Registry from './lib/Registry.svelte'
  import { app, changedKeys, init, revert, startWrite, validateNow } from './lib/store.svelte.js'
  import { i18n, setLang, t } from './lib/i18n.svelte.js'

  onMount(() => {
    document.documentElement.lang = i18n.lang
    init()
  })

  const changed = $derived(changedKeys())
  const hasErrors = $derived(Object.keys(app.errors).length > 0)
  const canWrite = $derived(!!app.port && changed.length > 0 && !hasErrors && !app.jobActive)

  // live validation (single source of truth lives in Go)
  $effect(() => {
    // re-run whenever the form or the baseline changes
    JSON.stringify(app.form)
    app.baseline
    validateNow()
  })
</script>

<div class="shell">
  <header class="topbar">
    <div class="brand">
      <h1>{t('appTitle')}</h1>
      <span>{t('appSubtitle')}</span>
    </div>
    <div class="tabs" role="tablist">
      <button class="tab" role="tab" aria-selected={app.tab === 'configure'} onclick={() => (app.tab = 'configure')}>{t('tabConfigure')}</button>
      <button class="tab" role="tab" aria-selected={app.tab === 'registry'} onclick={() => (app.tab = 'registry')}>
        {t('tabRegistry')}{#if app.history.length} <span class="badge">{app.history.length}</span>{/if}
      </button>
    </div>
    <span class="spacer"></span>
    <div class="lang" role="group" aria-label={t('language')}>
      <button aria-pressed={i18n.lang === 'es'} onclick={() => setLang('es')}>ES</button>
      <button aria-pressed={i18n.lang === 'en'} onclick={() => setLang('en')}>EN</button>
    </div>
  </header>

  <div class="view">
    {#if app.tab === 'configure'}
      <div class="cfg-wrap">
        <div class="configure">
          <aside class="sidebar"><PortPanel /></aside>

          <section class="main">
            <div class="main-scroll">
              {#if app.baseline}
                <div class="banner">✓ {t('loadedFromDevice')}</div>
              {:else}
                <div class="banner warn">{t('notReadYet')}</div>
              {/if}
              <ConfigForm />
            </div>
          </section>
        </div>

        <div class="actionbar">
          <div class="summary">
            {#if hasErrors}
              {t('fixErrors')}
            {:else if changed.length}
              <b>{t('changes', changed.length)}</b>
            {:else}
              {t('nothingToWrite')}
            {/if}
          </div>
          <button class="btn" onclick={revert} disabled={changed.length === 0 || app.jobActive}>{t('revert')}</button>
          <button class="btn primary" disabled={!canWrite} onclick={startWrite}>{t('writeBtn')}</button>
        </div>
      </div>
    {:else}
      <Registry />
    {/if}
  </div>
</div>

<JobDialog />
{#if app.toast}<div class="toast" role="status">{app.toast}</div>{/if}
