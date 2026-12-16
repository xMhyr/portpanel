<script setup>
import { reactive, ref, onMounted } from 'vue'
import { t, i18n, setLang, errText } from '../i18n.js'
import { get, put } from '../api.js'
import { prefs, rateUnits, totalUnits } from '../format.js'
import { confirmBox, toast } from '../ui.js'

const panel = reactive({ listen: '', port: 0, base_path: '', tls_cert: '', tls_key: '' })
const account = reactive({ username: '', current_password: '', new_password: '' })
const panelErr = ref('')
const accErr = ref('')
const moving = ref(false)

onMounted(async () => {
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
  <div class="split-even">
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
</template>
