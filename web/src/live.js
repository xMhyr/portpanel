import { reactive, shallowRef } from 'vue'
import { base } from './api.js'

const HISTORY = 90 // seconds kept for charts

// Latest frame from the server (see stats.Frame on the Go side).
export const live = shallowRef(null)
export const conn = reactive({ connected: false })
// Ring of recent samples for the charts: times, network rates and CPU %
export const history = { t: [], tx: [], rx: [], cpu: [], version: reactive({ n: 0 }) }

let es = null

export function startLive() {
  if (es) return
  es = new EventSource(base + 'api/stream')
  es.onopen = () => { conn.connected = true }
  es.onerror = () => { conn.connected = false }
  es.onmessage = (ev) => {
    const f = JSON.parse(ev.data)
    live.value = f
    history.t.push(f.t / 1000)
    history.tx.push(f.net[0])
    history.rx.push(f.net[1])
    history.cpu.push(f.sys ? f.sys.cpu : null)
    if (history.t.length > HISTORY) {
      history.t.shift(); history.tx.shift(); history.rx.shift(); history.cpu.shift()
    }
    history.version.n++
  }
}

export function stopLive() {
  if (es) { es.close(); es = null }
  conn.connected = false
}

/** live values of one forward: [upRate, downRate, upTotal, downTotal] */
export function fw(id) {
  return live.value?.fw?.[id] || null
}
