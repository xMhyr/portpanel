<script setup>
import { reactive, ref, onMounted } from 'vue'
import { t, i18n, setLang, errText } from '../i18n.js'
import { get, put } from '../api.js'
import { prefs, rateUnits, totalUnits } from '../format.js'
import { confirmBox, toast } from '../ui.js'

const panel = reactive({ listen: '', port: 0, base_path: '/', tls_cert: '', tls_key: '' })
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
  if (!(await confirmBox(t('set.restartWarn')))) return
  try {
    const r = await put('settings/panel', { ...panel, port: Number(panel.port) })
    moving.value = true
    const p = r.panel
    const scheme = p.tls_cert ? 'https:' : 'http:'
    const url = `${scheme}//${location.hostname}:${p.port}${p.base_path}`
    setTimeout(() => { location.href = url }, 3500)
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

const unitLabel = (u) => (u === 'auto_bytes' ? t('set.autoBytes') : u === 'auto_bits' ? t('set.autoBits') : u === 'auto' ? t('set.auto') : u)
</script>

<template>
  <div class="grid g2">
    <div class="card">
      <h2 style="margin-bottom: 0.75rem">{{ t('set.display') }}</h2>
      <div class="fields2">
        <label class="field"><span>{{ t('set.language') }}</span>
          <select :value="i18n.lang" @change="setLang($event.target.value)">
            <option value="fa">فارسی</option>
            <option value="en">English</option>
          </select>
        </label>
        <label class="field"><span>{{ t('set.theme') }}</span>
          <select v-model="prefs.theme">
            <option value="dark">{{ t('set.dark') }}</option>
            <option value="light">{{ t('set.light') }}</option>
          </select>
        </label>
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

    <form class="card" @submit.prevent="saveAccount">
      <h2 style="margin-bottom: 0.75rem">{{ t('set.account') }}</h2>
      <p v-if="accErr" class="form-error">{{ accErr }}</p>
      <label class="field"><span>{{ t('set.username') }}</span>
        <input v-model="account.username" class="ltr" autocomplete="username" minlength="3" maxlength="32" />
      </label>
      <div class="fields2">
        <label class="field"><span>{{ t('set.currentPass') }}</span>
          <input v-model="account.current_password" class="ltr" type="password" autocomplete="current-password" required />
        </label>
        <label class="field"><span>{{ t('set.newPass') }}</span>
          <input v-model="account.new_password" class="ltr" type="password" autocomplete="new-password" minlength="8" maxlength="72" />
        </label>
      </div>
      <button class="primary" type="submit">{{ t('common.save') }}</button>
    </form>

    <form class="card" @submit.prevent="savePanel">
      <h2 style="margin-bottom: 0.75rem">{{ t('set.panel') }}</h2>
      <div v-if="moving" class="alert info">{{ t('set.moving') }}</div>
      <p v-if="panelErr" class="form-error">{{ panelErr }}</p>
      <div class="fields2">
        <label class="field"><span>{{ t('set.port') }}</span>
          <input v-model="panel.port" class="ltr" type="number" min="1" max="65535" required />
        </label>
        <label class="field"><span>{{ t('set.path') }}</span>
          <input v-model.trim="panel.base_path" class="ltr" pattern="[A-Za-z0-9_\-]*" maxlength="64" />
        </label>
      </div>
      <label class="field"><span>{{ t('set.listen') }}</span>
        <input v-model.trim="panel.listen" class="ltr" placeholder="0.0.0.0" />
      </label>
      <label class="field"><span>{{ t('set.cert') }}</span>
        <input v-model.trim="panel.tls_cert" class="ltr" placeholder="/root/cert/fullchain.pem" />
      </label>
      <label class="field"><span>{{ t('set.key') }}</span>
        <input v-model.trim="panel.tls_key" class="ltr" placeholder="/root/cert/privkey.pem" />
      </label>
      <p class="muted small">{{ t('set.https') }}</p>
      <button class="primary" type="submit" :disabled="moving">{{ t('common.save') }}</button>
    </form>
  </div>
</template>
