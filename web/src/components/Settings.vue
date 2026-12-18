<script setup>
import { reactive, ref, computed, onMounted } from 'vue'
import { t, i18n, setLang, errText } from '../i18n.js'
import { get, put, post } from '../api.js'
import { prefs, rateUnits, totalUnits } from '../format.js'
import { confirmBox, toast } from '../ui.js'

const panel = reactive({ listen: '', port: 0, base_path: '', tls_cert: '', tls_key: '' })
const account = reactive({ username: '', current_password: '', new_password: '' })
const panelErr = ref('')
const accErr = ref('')
const moving = ref(false)

// connection table: empty fields mean automatic
const conn = reactive({ max: '', idle: '' })
const connStatus = ref(null)
const connErr = ref('')
const idleChoices = [15, 30, 60, 120, 360, 1440]
function loadConn(r) {
  connStatus.value = r.status
  conn.max = r.policy.max || ''
  conn.idle = r.policy.idle_timeout ? r.policy.idle_timeout / 60 : ''
}
const fmtN = (n) => Number(n).toLocaleString('en-US')
const fmtIdle = (sec) => sec % 3600 === 0 ? t('set.hours', { n: sec / 3600 }) : t('set.minutes', { n: Math.round(sec / 60) })
// memory one full table would take
const connMem = computed(() => {
  const st = connStatus.value
  if (!st) return ''
  const n = Number(conn.max) || st.auto_max
  const mb = Math.round(n * st.entry_bytes / 1048576)
  return t('set.connMem', { n: fmtN(n), mb, pct: st.ram_mib ? Math.round(mb * 100 / st.ram_mib) : '?' })
})
const restarting = ref(false)
async function restartConns() {
  if (!(await confirmBox(t('set.restartConfirm'), { danger: true, action: t('set.restartConns') }))) return
  restarting.value = true
  try {
    const r = await post('connections/restart')
    connStatus.value = r.status
    toast(t('set.restarted', { n: fmtN(r.cut) }))
  } catch (e) {
    connErr.value = errText(e)
  } finally {
    restarting.value = false
  }
}
async function saveConn() {
  connErr.value = ''
  try {
    loadConn(await put('settings/connections', { max: Number(conn.max) || 0, idle_timeout: (Number(conn.idle) || 0) * 60 }))
    toast(t('set.saved'))
  } catch (e) {
    connErr.value = errText(e)
  }
}

// old IPs: forwarded traffic to them is refused so users move to the new IP
const retired = ref(null)
const retiredIP = ref('')
const retiredErr = ref('')
const retiredBusy = ref(false)
async function saveRetired(ips) {
  retiredErr.value = ''
  retiredBusy.value = true
  try {
    const r = await put('settings/retired', { ips })
    retired.value = r
    return r
  } catch (e) {
    retiredErr.value = errText(e)
    return null
  } finally {
    retiredBusy.value = false
  }
}
async function addRetired() {
  const ip = retiredIP.value.trim()
  if (!ip) return
  if (!(await confirmBox(t('set.retiredConfirm', { ip }), { danger: true, action: t('set.retiredAdd') }))) return
  const r = await saveRetired([...retired.value.ips.map((x) => x.ip), ip])
  if (r) {
    retiredIP.value = ''
    toast(t('set.retiredDone', { n: fmtN(r.cut), ip }))
  }
}
async function freeRetired(ip) {
  if (await saveRetired(retired.value.ips.map((x) => x.ip).filter((x) => x !== ip))) toast(t('set.retiredFreed', { ip }))
}

onMounted(async () => {
  get('settings/connections').then(loadConn).catch(() => {})
  get('settings/retired').then((r) => { retired.value = r }).catch(() => {})
  const r = await get('settings/panel')
  Object.assign(panel, r.panel)
  panel.base_path = panel.base_path.replace(/^\/|\/$/g, '')
  account.username = r.user
})

async function savePanel() {
  panelErr.value = ''
  if (!(await confirmBox(t('set.restartWarn'), { action: t('set.savePanel') }))) return
  try {
    const r = await put('settings/panel', { ...panel, port: Number(panel.port) })
    moving.value = true
    const p = r.panel
    const scheme = p.tls_cert ? 'https:' : 'http:'
    setTimeout(() => { location.href = `${scheme}//${location.hostname}:${p.port}${p.base_path}` }, 3500)
  } catch (e) {
    panelErr.value = errText(e)
  }
}

async function saveAccount() {
  accErr.value = ''
  try {
    await put('settings/account', account)
    account.current_password = ''
    account.new_password = ''
    toast(t('set.saved'))
  } catch (e) {
    accErr.value = errText(e)
  }
}

const unitLabel = (u) => ({ auto_bytes: t('set.autoBytes'), auto_bits: t('set.autoBits'), auto: t('set.auto') })[u] || u
</script>

<template>
  <div class="page-head"><h1>{{ t('nav.settings') }}</h1></div>
  <div class="settings-cols">
    <div class="stack">
    <section class="panel">
      <div class="panel-head"><h2>{{ t('set.display') }}</h2><span class="muted small">{{ t('set.displayHint') }}</span></div>
      <div class="panel-body">
        <div class="fields">
          <label class="field"><span>{{ t('set.language') }}</span>
            <select :value="i18n.lang" @change="setLang($event.target.value)">
              <option value="fa">فارسی</option>
              <option value="en">English</option>
            </select>
          </label>
          <div class="field">
            <span id="theme-l">{{ t('set.theme') }}</span>
            <div class="seg" role="radiogroup" aria-labelledby="theme-l">
              <label><input type="radio" v-model="prefs.theme" value="dark" />{{ t('set.dark') }}</label>
              <label><input type="radio" v-model="prefs.theme" value="black" />{{ t('set.black') }}</label>
              <label><input type="radio" v-model="prefs.theme" value="light" />{{ t('set.light') }}</label>
            </div>
          </div>
          <label class="field"><span>{{ t('set.rateUnit') }}</span>
            <select v-model="prefs.rateUnit">
              <option v-for="u in rateUnits" :key="u" :value="u">{{ unitLabel(u) }}</option>
            </select>
          </label>
          <label class="field"><span>{{ t('set.totalUnit') }}</span>
            <select v-model="prefs.totalUnit">
              <option v-for="u in totalUnits" :key="u" :value="u">{{ unitLabel(u) }}</option>
            </select>
          </label>
        </div>
      </div>
    </section>

    <form class="panel" @submit.prevent="savePanel">
      <div class="panel-head"><h2>{{ t('set.panel') }}</h2></div>
      <div class="panel-body">
        <div v-if="moving" class="alert info" role="status">{{ t('set.moving') }}</div>
        <p v-if="panelErr" class="form-error" role="alert">{{ panelErr }}</p>
        <div class="fields">
          <label class="field"><span>{{ t('set.port') }}</span>
            <input v-model="panel.port" class="ltr" type="number" min="1" max="65535" required />
          </label>
          <label class="field"><span>{{ t('set.path') }}</span>
            <input v-model.trim="panel.base_path" class="ltr" pattern="[A-Za-z0-9_\-]*" maxlength="64" spellcheck="false" />
          </label>
        </div>
        <label class="field"><span>{{ t('set.listen') }}</span>
          <input v-model.trim="panel.listen" class="ltr" :placeholder="t('set.listenPh')" spellcheck="false" />
        </label>
        <div class="fields">
          <label class="field"><span>{{ t('set.cert') }}</span>
            <input v-model.trim="panel.tls_cert" class="ltr" placeholder="/root/cert/fullchain.pem" spellcheck="false" />
          </label>
          <label class="field"><span>{{ t('set.key') }}</span>
            <input v-model.trim="panel.tls_key" class="ltr" placeholder="/root/cert/privkey.pem" spellcheck="false" />
          </label>
        </div>
        <p class="muted small" style="margin: -4px 0 16px">{{ t('set.https') }}</p>
        <button class="ink" type="submit" :disabled="moving">{{ t('set.savePanel') }}</button>
      </div>
    </form>
    </div>
    <div class="stack">
    <form class="panel" @submit.prevent="saveAccount">
      <div class="panel-head"><h2>{{ t('set.account') }}</h2></div>
      <div class="panel-body">
        <p v-if="accErr" class="form-error" role="alert">{{ accErr }}</p>
        <label class="field"><span>{{ t('set.username') }}</span>
          <input v-model="account.username" class="ltr" autocomplete="username" minlength="3" maxlength="32" />
        </label>
        <label class="field"><span>{{ t('set.currentPass') }}</span>
          <input v-model="account.current_password" class="ltr" type="password" autocomplete="current-password" required />
        </label>
        <label class="field"><span>{{ t('set.newPass') }}</span>
          <input v-model="account.new_password" class="ltr" type="password" autocomplete="new-password" minlength="8" maxlength="72" />
          <small>{{ t('set.newPassHint') }}</small>
        </label>
        <button class="ink" type="submit">{{ t('set.saveAccount') }}</button>
      </div>
    </form>
    </div>
    <div class="stack">
    <form v-if="connStatus && connStatus.supported" class="panel" @submit.prevent="saveConn">
      <div class="panel-head"><h2>{{ t('set.conns') }}</h2>
        <span class="muted small"><bdi dir="ltr">{{ fmtN(connStatus.count) }} / {{ fmtN(connStatus.max) }}</bdi> {{ t('set.connsNow') }}</span>
      </div>
      <div class="panel-body">
        <p v-if="connErr" class="form-error" role="alert">{{ connErr }}</p>
        <p class="muted small" style="margin: 0 0 14px">{{ t('set.connsIntro') }}</p>
        <div class="fields">
          <label class="field"><span>{{ t('set.connMax') }}</span>
            <input v-model="conn.max" class="ltr" type="number" min="16384" max="4194304" step="1024"
              :placeholder="t('set.autoVal', { v: fmtN(connStatus.auto_max) })" />
            <small>{{ connMem }}</small>
          </label>
          <label class="field"><span>{{ t('set.connIdle') }}</span>
            <select v-model="conn.idle">
              <option value="">{{ t('set.autoIdle') }}</option>
              <option v-for="m in idleChoices" :key="m" :value="m">{{ fmtIdle(m * 60) }}</option>
              <option v-if="conn.idle && !idleChoices.includes(Number(conn.idle))" :value="conn.idle">{{ fmtIdle(conn.idle * 60) }}</option>
            </select>
            <small>{{ t('set.connIdleHint') }}</small>
          </label>
        </div>
        <p class="muted small" style="margin: -4px 0 16px">{{ t('set.connsNowDetail', { idle: fmtIdle(connStatus.idle_timeout), b: fmtN(connStatus.buckets) }) }}</p>
        <div style="display: flex; gap: 10px; flex-wrap: wrap">
          <button class="ink" type="submit">{{ t('set.saveConns') }}</button>
          <button class="danger" type="button" :disabled="restarting" @click="restartConns">{{ t('set.restartConns') }}</button>
        </div>
        <p class="muted small" style="margin: 10px 0 0">{{ t('set.restartHint') }}</p>
      </div>
    </form>

    <form v-if="retired" class="panel" @submit.prevent="addRetired">
      <div class="panel-head"><h2>{{ t('set.retired') }}</h2></div>
      <div class="panel-body">
        <p v-if="retiredErr" class="form-error" role="alert">{{ retiredErr }}</p>
        <p class="muted small" style="margin: 0 0 10px">{{ t('set.retiredIntro') }}</p>
        <p class="muted small" style="margin: 0 0 14px">{{ t('set.retiredTip') }}</p>
        <ul v-if="retired.ips.length" class="retired-list">
          <li v-for="r in retired.ips" :key="r.ip">
            <div>
              <bdi class="ltr retired-ip">{{ r.ip }}</bdi>
              <small class="muted">{{ r.on_server ? t('set.retiredOn') : t('set.retiredOff') }}</small>
            </div>
            <button type="button" :disabled="retiredBusy" @click="freeRetired(r.ip)">{{ t('set.retiredFree') }}</button>
          </li>
        </ul>
        <label class="field"><span>{{ t('set.retiredPh') }}</span>
          <input v-model.trim="retiredIP" class="ltr" inputmode="decimal" maxlength="15" spellcheck="false" required />
          <small v-if="retired.primary">{{ t('set.retiredPrimary', { ip: retired.primary }) }}</small>
        </label>
        <button class="danger" type="submit" :disabled="retiredBusy || !retiredIP">{{ t('set.retiredAdd') }}</button>
      </div>
    </form>
    </div>
  </div>
</template>
