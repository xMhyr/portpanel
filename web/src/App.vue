<script setup>
import { ref, onMounted, onBeforeUnmount, computed } from 'vue'
import { i18n, t, setLang } from './i18n.js'
import { get, post, setUnauthorizedHandler } from './api.js'
import { startLive, stopLive, conn } from './live.js'
import { toasts, dialog, closeDialog } from './ui.js'
import { prefs } from './format.js'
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

function onHash() { route.value = location.hash.slice(2) || 'dashboard' }

async function loadInfo() {
  try { info.value = await get('info') } catch { /* handled by 401 hook */ }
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

let infoTimer
onMounted(async () => {
  window.addEventListener('hashchange', onHash)
  try {
    const s = await get('session')
    if (s.authenticated) await enter()
    else state.value = 'login'
  } catch {
    state.value = 'login'
  }
  infoTimer = setInterval(() => state.value === 'app' && loadInfo(), 30000)
})
onBeforeUnmount(() => { window.removeEventListener('hashchange', onHash); clearInterval(infoTimer) })
</script>

<template>
  <div v-if="state === 'loading'" class="login-wrap muted">{{ t('common.loading') }}</div>
  <Login v-else-if="state === 'login'" @done="enter" />
  <template v-else>
    <header class="topbar">
      <div class="brand"><span class="logo">⇄</span>{{ t('app') }}</div>
      <nav class="nav">
        <a v-for="(_, k) in pages" :key="k" :href="'#/' + k" :class="{ active: route === k }">{{ t('nav.' + k) }}</a>
      </nav>
      <div class="top-actions">
        <span class="dot" :class="conn.connected ? 'ok' : 'bad'" :title="t('common.live')"></span>
        <button class="ghost" @click="setLang(i18n.lang === 'fa' ? 'en' : 'fa')">{{ i18n.lang === 'fa' ? 'EN' : 'فا' }}</button>
        <button class="ghost icon" @click="prefs.theme = prefs.theme === 'dark' ? 'light' : 'dark'" :title="t('set.theme')">
          {{ prefs.theme === 'dark' ? '☀' : '☾' }}
        </button>
        <button class="ghost" @click="logout">{{ t('logout') }}</button>
      </div>
    </header>
    <main>
      <div v-if="info && !info.engine.ready" class="alert error">
        <b>{{ t('err.engine') }}:</b> <code>{{ info.engine.error }}</code>
      </div>
      <component :is="page" :info="info" @refresh-info="loadInfo" />
    </main>
  </template>

  <div v-if="dialog.open" class="overlay" @click.self="closeDialog(false)">
    <div class="modal" role="dialog">
      <div class="body">{{ dialog.text }}</div>
      <footer>
        <button @click="closeDialog(false)">{{ t('common.cancel') }}</button>
        <button :class="dialog.danger ? 'danger solid' : 'primary'" @click="closeDialog(true)">{{ t('common.confirm') }}</button>
      </footer>
    </div>
  </div>

  <div class="toasts">
    <div v-for="x in toasts" :key="x.id" class="toast" :class="x.kind">{{ x.msg }}</div>
  </div>
</template>
