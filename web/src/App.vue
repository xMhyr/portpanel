<script setup>
import { ref, onMounted, onBeforeUnmount, computed } from 'vue'
import { i18n, t, setLang } from './i18n.js'
import { get, post, setUnauthorizedHandler } from './api.js'
import { startLive, stopLive, conn, live } from './live.js'
import { toasts, dialog, closeDialog } from './ui.js'
import { prefs } from './format.js'
import Icon from './components/Icon.vue'
import Wordmark from './components/Wordmark.vue'
import Login from './components/Login.vue'
import Dashboard from './components/Dashboard.vue'
import Forwards from './components/Forwards.vue'
import Backup from './components/Backup.vue'
import Settings from './components/Settings.vue'

const state = ref('loading') // loading | login | app
const info = ref(null)
const route = ref(location.hash.slice(2) || 'dashboard')
const pages = { dashboard: Dashboard, forwards: Forwards, backup: Backup, settings: Settings }
const page = computed(() => pages[route.value] || Dashboard)

// server pressure warnings, most serious first
const alerts = computed(() => [...(live.value?.sys?.alerts || [])].sort((a, b) => (b.level === 'crit') - (a.level === 'crit')))

// theme button cycles dark -> deep dark -> light
const themes = ['dark', 'black', 'light']
function nextTheme() { prefs.theme = themes[(themes.indexOf(prefs.theme) + 1) % themes.length] }

function onHash() { route.value = location.hash.slice(2) || 'dashboard' }

async function loadInfo() {
  try { info.value = await get('info') } catch { /* 401 handled globally */ }
}

async function enter() {
  state.value = 'app'
  await loadInfo()
  startLive()
}

async function logout() {
  await post('logout').catch(() => {})
  stopLive()
  state.value = 'login'
}

setUnauthorizedHandler(() => { stopLive(); state.value = 'login' })

function onKey(e) { if (e.key === 'Escape' && dialog.open) closeDialog(false) }

let infoTimer
onMounted(async () => {
  window.addEventListener('hashchange', onHash)
  window.addEventListener('keydown', onKey)
  try {
    const s = await get('session')
    if (s.authenticated) await enter()
    else state.value = 'login'
  } catch {
    state.value = 'login'
  }
  infoTimer = setInterval(() => state.value === 'app' && loadInfo(), 30000)
})
onBeforeUnmount(() => {
  window.removeEventListener('hashchange', onHash)
  window.removeEventListener('keydown', onKey)
  clearInterval(infoTimer)
})
</script>

<template>
  <div v-if="state === 'loading'" class="login-wrap muted">{{ t('common.loading') }}</div>
  <Login v-else-if="state === 'login'" @done="enter" />
  <template v-else>
    <header class="topbar">
      <Wordmark />
      <nav class="nav">
        <a v-for="(_, k) in pages" :key="k" :href="'#/' + k" :class="{ active: route === k }"
          :aria-current="route === k ? 'page' : undefined">{{ t('nav.' + k) }}</a>
      </nav>
      <div class="bar-tools">
        <div class="live-state" :class="{ ok: conn.connected }" role="status">
          <i></i><span>{{ conn.connected ? t('bar.live') : t('bar.offline') }}</span>
        </div>
        <button class="quiet" @click="setLang(i18n.lang === 'fa' ? 'en' : 'fa')" :lang="i18n.lang === 'fa' ? 'en' : 'fa'">
          {{ t('bar.lang') }}
        </button>
        <button class="quiet icon" @click="nextTheme" :aria-label="t('bar.theme', { name: t('set.' + prefs.theme) })"
          :title="t('bar.theme', { name: t('set.' + prefs.theme) })">
          <Icon :name="{ light: 'sun', dark: 'moon', black: 'contrast' }[prefs.theme]" :size="17" />
        </button>
        <button class="quiet icon" @click="logout" :aria-label="t('bar.logout')" :title="t('bar.logout')">
          <Icon name="logout" :size="17" />
        </button>
      </div>
    </header>
    <main>
      <div v-if="info && !info.engine.ready" class="alert error" role="alert">
        <Icon name="alert" :size="18" />
        <div><strong>{{ t('err.engine') }}</strong><br /><code class="ltr">{{ info.engine.error }}</code></div>
      </div>
      <div v-for="a in alerts" :key="a.code" class="alert" :class="a.level" role="alert">
        <Icon name="alert" :size="18" />
        <div><strong>{{ t('alerts.' + a.code + '.title', { v: Math.round(a.value) }) }}</strong><br />{{ t('alerts.' + a.code + '.hint') }}</div>
      </div>
      <component :is="page" :info="info" />
    </main>
  </template>

  <div v-if="dialog.open" class="scrim" @click.self="closeDialog(false)">
    <div class="dialog" role="alertdialog" aria-modal="true" aria-describedby="dlg-msg">
      <div class="body"><p id="dlg-msg" class="msg">{{ dialog.text }}</p></div>
      <footer>
        <button @click="closeDialog(false)">{{ t('common.cancel') }}</button>
        <button :class="dialog.danger ? 'danger-fill' : 'ink'" @click="closeDialog(true)" autofocus>
          {{ dialog.action || t('common.confirm') }}
        </button>
      </footer>
    </div>
  </div>

  <div class="toasts" aria-live="polite">
    <div v-for="x in toasts" :key="x.id" class="toast" :class="x.kind">{{ x.msg }}</div>
  </div>
</template>
