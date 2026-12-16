import { reactive, watch } from 'vue'

export const prefs = reactive({
  rateUnit: localStorage.getItem('pp_rate') || 'auto_bytes',
  totalUnit: localStorage.getItem('pp_total') || 'auto',
  theme: localStorage.getItem('pp_theme') || 'dark',
})
watch(() => prefs.rateUnit, (v) => localStorage.setItem('pp_rate', v))
watch(() => prefs.totalUnit, (v) => localStorage.setItem('pp_total', v))
watch(() => prefs.theme, (v) => { localStorage.setItem('pp_theme', v); applyTheme() }, { immediate: false })
export function applyTheme() { document.documentElement.dataset.theme = prefs.theme }
applyTheme()

export const rateUnits = ['auto_bytes', 'auto_bits', 'KB/s', 'MB/s', 'Kbps', 'Mbps', 'Gbps']
export const totalUnits = ['auto', 'MB', 'GB', 'TB']

const fixed = (v) => (v >= 100 ? v.toFixed(0) : v >= 10 ? v.toFixed(1) : v.toFixed(2))

function auto(v, step, units) {
  let i = 0
  while (v >= step && i < units.length - 1) { v /= step; i++ }
  return `${fixed(v)} ${units[i]}`
}

/** bytes per second -> string in the chosen unit. Bytes use 1024, bits use 1000. */
export function rate(bps) {
  bps = bps || 0
  switch (prefs.rateUnit) {
    case 'auto_bits': return auto(bps * 8, 1000, ['bps', 'Kbps', 'Mbps', 'Gbps', 'Tbps'])
    case 'KB/s': return `${fixed(bps / 1024)} KB/s`
    case 'MB/s': return `${fixed(bps / 1048576)} MB/s`
    case 'Kbps': return `${fixed((bps * 8) / 1e3)} Kbps`
    case 'Mbps': return `${fixed((bps * 8) / 1e6)} Mbps`
    case 'Gbps': return `${fixed((bps * 8) / 1e9)} Gbps`
    default: return auto(bps, 1024, ['B/s', 'KB/s', 'MB/s', 'GB/s', 'TB/s'])
  }
}

/** rate split into number and unit, for large readouts */
export function rateParts(bps) {
  const s = rate(bps)
  const i = s.lastIndexOf(' ')
  return [s.slice(0, i), s.slice(i + 1)]
}

/** total bytes -> string */
export function bytes(n) {
  n = n || 0
  switch (prefs.totalUnit) {
    case 'MB': return `${fixed(n / 1048576)} MB`
    case 'GB': return `${fixed(n / 1073741824)} GB`
    case 'TB': return `${fixed(n / 1099511627776)} TB`
    default: return auto(n, 1024, ['B', 'KB', 'MB', 'GB', 'TB', 'PB'])
  }
}

export function duration(sec, lang) {
  const d = Math.floor(sec / 86400), h = Math.floor((sec % 86400) / 3600), m = Math.floor((sec % 3600) / 60)
  const u = lang === 'fa' ? ['روز', 'ساعت', 'دقیقه'] : ['d', 'h', 'm']
  const sp = lang === 'fa' ? ' ' : ''
  if (d) return `${d}${sp}${u[0]} ${h}${sp}${u[1]}`
  if (h) return `${h}${sp}${u[1]} ${m}${sp}${u[2]}`
  return `${m}${sp}${u[2]}`
}

export function date(v, lang) {
  if (!v) return ''
  const d = typeof v === 'number' ? new Date(v * 1000) : new Date(v)
  if (isNaN(d) || d.getFullYear() < 2000) return ''
  return d.toLocaleString(lang === 'fa' ? 'fa-IR' : 'en-GB', { dateStyle: 'medium', timeStyle: 'short' })
}

export const pct = (a, b) => (b ? Math.min(100, (a * 100) / b) : 0)
