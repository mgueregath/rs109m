<script>
  import { app, refreshPorts, startRead, startPassword } from './store.svelte.js'
  import { t } from './i18n.svelte.js'

  let newPass = $state('')
  let confirming = $state('') // '', 'setpass', 'clearpass'

  const selected = $derived(app.ports.find((p) => p.name === app.port))
  const label = (p) => {
    const extra = p.description || (p.recommended ? t('portRecommended') : '')
    return extra ? `${p.name} — ${extra}` : p.name
  }
  const validNew = $derived(/^[0-9]{1,6}$/.test(newPass))

  function run() {
    const kind = confirming
    confirming = ''
    startPassword(kind, kind === 'setpass' ? newPass : '')
    newPass = ''
  }
</script>

<div class="card">
  <div class="card-head">
    <h2>{t('stepConnect')}</h2>
    <span class="badge {selected ? 'ok' : ''}"><span class="dot {selected ? 'on' : ''}"></span>{selected ? selected.name : '—'}</span>
  </div>

  <div class="field">
    <label for="port">{t('port')}</label>
    <div class="input-row">
      <select id="port" bind:value={app.port} disabled={app.ports.length === 0}>
        {#if app.ports.length === 0}
          <option value="">{t('portNone')}</option>
        {/if}
        {#each app.ports as p (p.name)}
          <option value={p.name}>{label(p)}</option>
        {/each}
      </select>
      <button class="btn" onclick={refreshPorts} title={t('refresh')} aria-label={t('refresh')}>⟳</button>
    </div>
    <span class="hint">{t('portHint')}</span>
  </div>

  <button class="btn block" style="margin-top:14px" disabled={!app.port || app.jobActive} onclick={startRead}>
    {t('readBtn')}
  </button>
  <p class="hint" style="margin-top:6px">{t('readHint')}</p>
</div>

<div class="card">
  <h2>{t('howTitle')}</h2>
  <ol class="steps">
    <li>{t('how1')}</li>
    <li><b>{t('how2')}</b></li>
    <li>{t('how3')}</li>
  </ol>
</div>

<div class="card">
  <details>
    <summary>{t('advanced')}</summary>
    <div class="field" style="margin-top:12px">
      <label for="pw">{t('password')}</label>
      <input id="pw" type="password" inputmode="numeric" maxlength="6" bind:value={app.password} autocomplete="off" />
      <span class="hint">{t('passwordHint')}</span>
    </div>

    <div class="field" style="margin-top:14px">
      <label for="npw">{t('newPassword')}</label>
      <input id="npw" type="password" inputmode="numeric" maxlength="6" bind:value={newPass} autocomplete="off" />
    </div>
    <div class="input-row" style="margin-top:8px">
      <button class="btn sm" disabled={!validNew || !app.port || app.jobActive} onclick={() => (confirming = 'setpass')}>{t('setPassword')}</button>
      <button class="btn sm danger" disabled={!app.port || app.jobActive} onclick={() => (confirming = 'clearpass')}>{t('clearPassword')}</button>
    </div>
    <div class="banner warn" style="margin-top:10px">{t('passwordWarn')}</div>
  </details>
</div>

{#if confirming}
  <div class="backdrop" role="presentation" onclick={() => (confirming = '')}>
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <div class="dialog" role="dialog" aria-modal="true" tabindex="-1" onclick={(e) => e.stopPropagation()}>
      <h2>{confirming === 'setpass' ? t('setPassword') : t('clearPassword')}</h2>
      <p class="sub">{t('passwordWarn')}</p>
      <div class="actions">
        <button class="btn" onclick={() => (confirming = '')}>{t('cancel')}</button>
        <button class="btn primary" onclick={run}>{t('confirm')}</button>
      </div>
    </div>
  </div>
{/if}
