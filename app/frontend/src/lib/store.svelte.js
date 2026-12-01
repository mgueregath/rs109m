import { Events } from '@wailsio/runtime'
import { DeviceService } from '../../bindings/github.com/mgueregath/rs109m/app'
import { allKeys, emptyForm, fromForm, norm, toForm } from './constants.js'
import { t } from './i18n.svelte.js'

export const app = $state({
  tab: 'configure',
  ports: [],
  port: '',
  password: '',
  /** editable values (strings) */
  form: emptyForm(),
  /** values last read from a buoy (typed) or null */
  baseline: null,
  errors: {},
  /** latest status of the running/finished job; null = no dialog */
  job: null,
  jobActive: false,
  history: [],
  info: {},
  toast: '',
  /** keys written by the last successful write (template for the next buoy) */
  lastChanged: [],
})

let toastTimer
export function toast(msg) {
  app.toast = msg
  clearTimeout(toastTimer)
  toastTimer = setTimeout(() => (app.toast = ''), 4500)
}

// ---- ports ----

export async function refreshPorts() {
  try {
    const ports = (await DeviceService.ListPorts()) ?? []
    const same = JSON.stringify(ports) === JSON.stringify(app.ports)
    if (!same) app.ports = ports
    // keep the selection while it exists, otherwise pick the best candidate
    if (!ports.some((p) => p.name === app.port)) {
      app.port = ports[0]?.name ?? ''
    }
  } catch (e) {
    console.error('ListPorts', e)
  }
}

// ---- form helpers ----

/** Keys whose value differs from the buoy (or, without a baseline, that were filled in). */
export function changedKeys() {
  const keys = []
  for (const k of allKeys) {
    const v = app.form[k]
    if (app.baseline) {
      const b = app.baseline[k]
      if (norm(k, v) !== norm(k, b ?? '')) keys.push(k)
    } else if (String(v).trim() !== '') {
      keys.push(k)
    }
  }
  return keys
}

export function revert() {
  if (app.baseline) app.form = toForm(app.baseline)
  else app.form = emptyForm()
}

export async function validateNow() {
  const keys = changedKeys()
  if (keys.length === 0) {
    app.errors = {}
    return {}
  }
  try {
    const errs = (await DeviceService.Validate(fromForm(app.form), keys)) ?? {}
    app.errors = errs
    return errs
  } catch (e) {
    console.error('Validate', e)
    return {}
  }
}

// ---- jobs ----

function baseRequest(kind) {
  return {
    kind,
    port: app.port,
    password: app.password.trim(),
    newPassword: '',
    timeoutSec: 180,
    desired: fromForm(emptyForm()),
    keys: [],
    note: '',
  }
}

async function start(req) {
  app.job = {
    jobId: 0, kind: req.kind, state: 'waiting', attempts: 0, elapsedSec: 0,
    timeoutSec: req.timeoutSec, lastReply: 'silence', header: '', windowLeft: 0,
    code: '', detail: '', verified: false,
  }
  app.jobActive = true
  try {
    await DeviceService.StartJob(req)
  } catch (e) {
    app.jobActive = false
    app.job = { ...app.job, state: 'error', code: 'port_open', detail: String(e) }
  }
}

export const startRead = () => start(baseRequest('read'))

export async function startWrite() {
  const errs = await validateNow()
  const keys = changedKeys()
  if (keys.length === 0 || Object.keys(errs).length > 0) return false
  const req = baseRequest('write')
  req.desired = fromForm(app.form)
  req.keys = keys
  await start(req)
  return true
}

export function startPassword(kind, newPassword = '') {
  const req = baseRequest(kind)
  req.newPassword = newPassword
  return start(req)
}

export function cancelJob() {
  DeviceService.CancelJob()
}

export function closeJob() {
  app.job = null
}

/** After a successful write: keep the same settings and bump the name. */
export async function nextBeacon() {
  const after = app.job?.after
  const keys = app.lastChanged.length ? app.lastChanged : changedKeys()
  const next = emptyForm()
  if (after) {
    const filled = toForm(after)
    for (const k of keys) next[k] = filled[k]
    next.name = (await DeviceService.NextName(after.name)) || ''
    if (!keys.includes('name') && next.name) keys.push('name')
  }
  app.form = next
  app.baseline = null
  app.errors = {}
  closeJob()
}

function onJob(st) {
  if (!st) return
  if (st.state === 'cancelled') {
    app.job = null
    app.jobActive = false
    return
  }
  app.job = st
  if (['done', 'error', 'cancelled'].includes(st.state)) app.jobActive = false
  if (st.state !== 'done') return

  if (st.code === 'read' && st.config) {
    app.baseline = st.config
    app.form = toForm(st.config)
    app.errors = {}
    app.job = null
    toast(t('doneRead'))
  } else if (st.code === 'written' || st.code === 'written_unverified') {
    app.baseline = st.after
    app.form = toForm(st.after)
    app.errors = {}
    app.lastChanged = st.changed ?? []
    void loadHistory()
  }
}

// ---- registry ----

export async function loadHistory() {
  try {
    app.history = (await DeviceService.ListHistory()) ?? []
  } catch (e) {
    console.error('ListHistory', e)
  }
}

export async function deleteEntry(id) {
  await DeviceService.DeleteEntry(id)
  await loadHistory()
}

export async function saveNote(id, note) {
  await DeviceService.SetNote(id, note)
  const e = app.history.find((x) => x.id === id)
  if (e) e.note = note
}

export async function exportCsv() {
  return DeviceService.ExportCSV()
}

// ---- init ----

let started = false
export async function init() {
  if (started) return
  started = true
  Events.On('job', (ev) => onJob(ev.data))
  try {
    app.info = (await DeviceService.AppInfo()) ?? {}
  } catch {}
  await refreshPorts()
  await loadHistory()
  setInterval(refreshPorts, 2500)
}
