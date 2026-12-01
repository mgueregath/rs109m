<script>
  import Field from './Field.svelte'
  import { app, changedKeys } from './store.svelte.js'
  import { i18n, t } from './i18n.svelte.js'
  import { intervals, intervalLabel, shipTypes } from './constants.js'
  import { DeviceService } from '../../bindings/github.com/mgueregath/rs109m/app'

  const changed = $derived(changedKeys())
  const mod = (k) => changed.includes(k)
  const err = (k) => (app.errors[k] ? t('v_' + app.errors[k]) : '')

  // ship type: known code in the list, otherwise "custom"
  const known = $derived(shipTypes.some((s) => String(s.code) === String(app.form.shipType)))
  let customShip = $state(false)
  const shipSelect = $derived(customShip || (app.form.shipType !== '' && !known) ? 'custom' : app.form.shipType)

  function onShip(e) {
    const v = e.target.value
    if (v === 'custom') {
      customShip = true
    } else {
      customShip = false
      app.form.shipType = v
    }
  }

  // interval: keep the current value selectable even if it is not a multiple of 30
  const intervalOptions = $derived(
    app.form.intervalSec !== '' && !intervals.includes(Number(app.form.intervalSec))
      ? [...intervals, Number(app.form.intervalSec)].sort((a, b) => a - b)
      : intervals,
  )

  const length = $derived((Number(app.form.refA) || 0) + (Number(app.form.refB) || 0))
  const width = $derived((Number(app.form.refC) || 0) + (Number(app.form.refD) || 0))

  let nextName = $state('')
  $effect(() => {
    const n = app.form.name
    if (!n) {
      nextName = ''
      return
    }
    DeviceService.NextName(n).then((v) => (nextName = v || ''))
  })

  function useNext() {
    if (nextName) app.form.name = nextName
  }
</script>

<div class="card">
  <h2>{t('secIdent')}</h2>
  <div class="grid c2">
    <Field label={t('name')} id="f-name" hint={t('nameHint')} error={err('name')} modified={mod('name')}>
      <div class="input-row">
        <input id="f-name" type="text" maxlength="20" class="mono" class:changed={mod('name')} class:invalid={err('name')}
          bind:value={app.form.name} oninput={(e) => (app.form.name = e.target.value.toUpperCase())} autocomplete="off" />
      </div>
      {#if nextName && nextName !== app.form.name}
        <button class="btn sm ghost" style="align-self:flex-start;padding-left:0" onclick={useNext}>
          {t('nameNext')} <b class="mono">{nextName}</b>
        </button>
      {/if}
    </Field>

    <Field label={t('mmsi')} id="f-mmsi" hint={t('mmsiHint')} error={err('mmsi')} modified={mod('mmsi')}>
      <input id="f-mmsi" type="text" inputmode="numeric" maxlength="9" class="mono" class:changed={mod('mmsi')} class:invalid={err('mmsi')}
        bind:value={app.form.mmsi} oninput={(e) => (app.form.mmsi = e.target.value.replace(/\D/g, ''))} autocomplete="off" />
    </Field>

    <Field label={t('callsign')} id="f-callsign" hint={t('callsignHint')} error={err('callsign')} modified={mod('callsign')}>
      <input id="f-callsign" type="text" maxlength="7" class="mono" class:changed={mod('callsign')} class:invalid={err('callsign')}
        bind:value={app.form.callsign} oninput={(e) => (app.form.callsign = e.target.value.toUpperCase())} autocomplete="off" />
    </Field>

    <Field label={t('shipType')} id="f-type" error={err('shipType')} modified={mod('shipType')}>
      <select id="f-type" class:changed={mod('shipType')} class:invalid={err('shipType')} value={shipSelect} onchange={onShip}>
        {#if app.form.shipType === '' && !customShip}<option value="" disabled>—</option>{/if}
        {#each shipTypes as s (s.code)}
          <option value={String(s.code)}>{s[i18n.lang]} ({s.code})</option>
        {/each}
        <option value="custom">{t('shipTypeCustom')}</option>
      </select>
      {#if shipSelect === 'custom'}
        <input type="text" inputmode="numeric" maxlength="3" class="mono" style="margin-top:6px" class:invalid={err('shipType')}
          bind:value={app.form.shipType} oninput={(e) => (app.form.shipType = e.target.value.replace(/\D/g, ''))} placeholder="0–255" />
      {/if}
    </Field>
  </div>
</div>

<div class="card">
  <h2>{t('secTx')}</h2>
  <div class="grid c2">
    <Field label={t('interval')} id="f-int" error={err('intervalSec')} modified={mod('intervalSec')}>
      <select id="f-int" class:changed={mod('intervalSec')} class:invalid={err('intervalSec')} bind:value={app.form.intervalSec}>
        {#if app.form.intervalSec === ''}<option value="" disabled>—</option>{/if}
        {#each intervalOptions as s (s)}
          <option value={String(s)}>{intervalLabel(s)}</option>
        {/each}
      </select>
    </Field>
  </div>
</div>

<div class="card">
  <h2>{t('secDims')}</h2>
  <div class="grid c4">
    {#each [['refA', 'A'], ['refB', 'B'], ['refC', 'C'], ['refD', 'D']] as [k, l] (k)}
      <Field label={t(k)} id={'f-' + k} error={err(k)} modified={mod(k)}>
        <input id={'f-' + k} type="text" inputmode="numeric" maxlength="3" class="mono" class:changed={mod(k)} class:invalid={err(k)}
          bind:value={app.form[k]} oninput={(e) => (app.form[k] = e.target.value.replace(/\D/g, ''))} />
      </Field>
    {/each}
  </div>
  <div class="dim-sum">
    <span>{t('length')} (A+B): <b>{length} m</b></span>
    <span>{t('width')} (C+D): <b>{width} m</b></span>
  </div>
  <p class="hint" style="margin-top:6px">{t('refHint')} {t('batteryNote')}</p>
</div>

<div class="card">
  <details>
    <summary>{t('secDevice')}</summary>
    <div class="grid c3" style="margin-top:14px">
      <Field label={t('vendorId')} id="f-vendor" error={err('vendorId')} modified={mod('vendorId')}>
        <input id="f-vendor" type="text" maxlength="3" class="mono" class:changed={mod('vendorId')} class:invalid={err('vendorId')}
          bind:value={app.form.vendorId} oninput={(e) => (app.form.vendorId = e.target.value.toUpperCase())} />
      </Field>
      <Field label={t('unitModel')} id="f-model" error={err('unitModel')} modified={mod('unitModel')}>
        <input id="f-model" type="text" inputmode="numeric" maxlength="2" class="mono" class:changed={mod('unitModel')} class:invalid={err('unitModel')}
          bind:value={app.form.unitModel} oninput={(e) => (app.form.unitModel = e.target.value.replace(/\D/g, ''))} />
      </Field>
      <Field label={t('serial')} id="f-serial" hint={t('serialHint')} error={err('serial')} modified={mod('serial')}>
        <input id="f-serial" type="text" inputmode="numeric" maxlength="7" class="mono" class:changed={mod('serial')} class:invalid={err('serial')}
          bind:value={app.form.serial} oninput={(e) => (app.form.serial = e.target.value.replace(/\D/g, ''))} />
      </Field>
    </div>
  </details>
</div>
