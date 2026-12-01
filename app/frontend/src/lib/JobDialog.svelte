<script>
  import Diff from './Diff.svelte'
  import { app, cancelJob, closeJob, nextBeacon, startRead, startWrite } from './store.svelte.js'
  import { t } from './i18n.svelte.js'

  const job = $derived(app.job)
  const kindTitle = $derived(job ? t('job' + job.kind[0].toUpperCase() + job.kind.slice(1)) : '')

  const writing = $derived(job?.kind === 'write')
  const stepIndex = $derived.by(() => {
    switch (job?.state) {
      case 'waiting': return 0
      case 'reading': return 1
      case 'writing': return 2
      case 'verifying': return 3
      case 'done': return 4
      default: return 0
    }
  })
  const steps = $derived(
    writing
      ? [t('stepWait'), t('stepRead'), t('stepWriteS'), t('stepVerify')]
      : [t('stepWait'), t('stepRead')],
  )

  const mm = (s) => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
  const pct = $derived(job && job.timeoutSec ? Math.min(100, (job.elapsedSec / job.timeoutSec) * 100) : 0)
  const fw = $derived(job?.header === '0x28' ? t('fwNew') : job?.header === '0x59' ? t('fwOld') : '')
  const known = ['port_busy', 'port_missing', 'port_lost', 'port_open', 'no_response', 'asleep', 'rejected', 'bad_password',
    'protocol', 'read_failed', 'write_failed', 'invalid', 'no_changes', 'password_failed']
  const errKey = $derived(known.includes(job?.code) ? job.code : 'unknown')

  async function retry() {
    const kind = job.kind
    closeJob()
    if (kind === 'write') await startWrite()
    else if (kind === 'read') await startRead()
  }

  const canRetry = $derived(job && ['read', 'write'].includes(job.kind))
  const isSuccess = $derived(job?.state === 'done' && ['written', 'written_unverified'].includes(job.code))
</script>

{#if job}
  <div class="backdrop">
    <div class="dialog" role="dialog" aria-modal="true" aria-label={kindTitle}>
      {#if job.state === 'waiting' || job.state === 'reading' || job.state === 'writing' || job.state === 'verifying'}
        <h2>{kindTitle}</h2>
        <p class="sub">{app.port}{fw ? ` · ${t('firmware')} ${fw}` : ''}</p>

        {#if job.kind !== 'setpass' && job.kind !== 'clearpass'}
          <div class="progress" aria-hidden="true">
            {#each steps as s, i (s)}
              {#if i > 0}<div class="pline" class:done={stepIndex >= i}></div>{/if}
              <div class="pstep" class:active={stepIndex === i} class:done={stepIndex > i}>
                <div class="circle">{stepIndex > i ? '✓' : i + 1}</div>
                {s}
              </div>
            {/each}
          </div>
        {/if}

        {#if job.state === 'waiting'}
          <div class="power-box">
            <div class="pulse">⏻</div>
            <div>
              <h3>{t('powerCycleTitle')}</h3>
              <p>{t('powerCycleBody')}</p>
            </div>
          </div>
          <div class="stats">
            <div class="stat"><div class="k">{t('elapsed')}</div><div class="v">{mm(job.elapsedSec)} / {mm(job.timeoutSec)}</div></div>
            <div class="stat"><div class="k">{t('attempts')}</div><div class="v">{job.attempts}</div></div>
            <div class="stat"><div class="k">{t('lastReply')}</div><div class="v" style="font-size:0.8rem">{t('reply_' + job.lastReply)}</div></div>
          </div>
          <div class="bar"><i style="width:{pct}%"></i></div>
        {:else}
          <div class="banner">
            {t('connected')} · {job.state === 'reading' ? t('stepRead') : job.state === 'writing' ? t('stepWriteS') : t('stepVerify')}…
            {#if job.windowLeft > 0}<br /><span class="hint">{t('windowLeft', job.windowLeft)}</span>{/if}
          </div>
        {/if}

        <div class="actions">
          {#if job.state === 'waiting'}
            <button class="btn" onclick={cancelJob}>{t('cancel')}</button>
          {/if}
        </div>

      {:else if job.state === 'done'}
        <div class="result">
          <div class="mark {job.code === 'written_unverified' ? 'warn' : 'ok'}">{job.code === 'written_unverified' ? '!' : '✓'}</div>
          <div>
            <h2 style="margin:0">
              {#if job.code === 'written'}{t('doneWritten')}
              {:else if job.code === 'written_unverified'}{t('doneUnverified')}
              {:else if job.code === 'password_set'}{t('donePasswordSet')}
              {:else if job.code === 'password_cleared'}{t('donePasswordCleared')}
              {:else}{t('doneRead')}{/if}
            </h2>
            <p class="sub" style="margin:2px 0 0">
              {app.port}{fw ? ` · ${fw}` : ''}{#if isSuccess} · {t('savedToRegistry')}{/if}
            </p>
          </div>
        </div>
        {#if isSuccess}
          <Diff before={job.before} after={job.after} keys={job.changed} />
        {/if}
        <div class="actions">
          {#if isSuccess}
            <button class="btn" onclick={nextBeacon} title={t('nextBeaconHint')}>{t('nextBeacon')} →</button>
          {/if}
          <button class="btn primary" onclick={closeJob}>{t('close')}</button>
        </div>

      {:else if job.state === 'error'}
        <div class="result">
          <div class="mark err">✕</div>
          <div>
            <h2 style="margin:0">{t('err_' + errKey)}</h2>
            <p class="tip">{t('err_' + errKey + '_tip')}</p>
          </div>
        </div>
        {#if job.detail}<div class="tech"><b>{t('technical')}:</b> {job.detail}</div>{/if}
        <div class="actions">
          <button class="btn" onclick={closeJob}>{t('close')}</button>
          {#if canRetry && !['invalid', 'no_changes'].includes(job.code)}
            <button class="btn primary" onclick={retry}>{t('retry')}</button>
          {/if}
        </div>

      {:else}
        <h2>{kindTitle}</h2>
        <div class="actions"><button class="btn primary" onclick={closeJob}>{t('close')}</button></div>
      {/if}
    </div>
  </div>
{/if}
