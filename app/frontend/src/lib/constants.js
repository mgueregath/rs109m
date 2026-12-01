// AIS ship type codes that are useful for net locators / small craft.
export const shipTypes = [
  { code: 30, es: 'Pesquero', en: 'Fishing' },
  { code: 36, es: 'Velero', en: 'Sailing' },
  { code: 37, es: 'Embarcación de recreo', en: 'Pleasure craft' },
  { code: 31, es: 'Remolque', en: 'Towing' },
  { code: 52, es: 'Remolcador', en: 'Tug' },
  { code: 51, es: 'Búsqueda y rescate', en: 'Search and rescue' },
  { code: 50, es: 'Práctico', en: 'Pilot vessel' },
  { code: 53, es: 'Lancha de puerto', en: 'Port tender' },
  { code: 55, es: 'Autoridad', en: 'Law enforcement' },
  { code: 60, es: 'Pasaje', en: 'Passenger' },
  { code: 70, es: 'Carga', en: 'Cargo' },
  { code: 80, es: 'Petrolero', en: 'Tanker' },
  { code: 90, es: 'Otro', en: 'Other' },
  { code: 0, es: 'No disponible', en: 'Not available' },
]

export function shipTypeLabel(code, lang) {
  const s = shipTypes.find((x) => x.code === Number(code))
  return s ? `${s[lang] ?? s.es} (${s.code})` : String(code)
}

/** Transmit intervals: 30 s … 10 min in 30 s steps. */
export const intervals = Array.from({ length: 20 }, (_, i) => (i + 1) * 30)

export function intervalLabel(sec) {
  const m = Math.floor(sec / 60)
  const s = sec % 60
  if (m === 0) return `${s} s`
  return s === 0 ? `${m} min` : `${m} min ${s} s`
}

export const numericKeys = ['mmsi', 'intervalSec', 'shipType', 'unitModel', 'serial', 'refA', 'refB', 'refC', 'refD']
export const textKeys = ['name', 'callsign', 'vendorId']
export const allKeys = ['mmsi', 'name', 'intervalSec', 'shipType', 'callsign', 'vendorId', 'unitModel', 'serial', 'refA', 'refB', 'refC', 'refD']

/** Fields of the form as empty strings. */
export function emptyForm() {
  return Object.fromEntries(allKeys.map((k) => [k, '']))
}

/** Typed Fields -> form strings. */
export function toForm(f) {
  return Object.fromEntries(allKeys.map((k) => [k, f[k] === undefined || f[k] === null ? '' : String(f[k])]))
}

/** Normalise a form value for comparison (upper-cased trimmed text, numbers). */
export function norm(key, v) {
  if (v === '' || v === null || v === undefined) return ''
  if (textKeys.includes(key)) return String(v).trim().toUpperCase()
  return Number(v)
}

/** Form strings -> typed Fields (missing/blank values become 0 / ""). */
export function fromForm(form) {
  const f = {}
  for (const k of allKeys) {
    if (numericKeys.includes(k)) f[k] = form[k] === '' ? 0 : Number(form[k])
    else f[k] = String(form[k] ?? '').trim().toUpperCase()
  }
  return f
}
