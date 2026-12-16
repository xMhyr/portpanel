<script setup>
import { ref } from 'vue'
import { t, errText } from '../i18n.js'
import { base, api } from '../api.js'
import { confirmBox, toast } from '../ui.js'

const file = ref(null)
const mode = ref('merge')
const keepTraffic = ref(true)
const result = ref(null)
const error = ref('')
const busy = ref(false)

function pick(e) {
  file.value = e.target.files[0] || null
  result.value = null
  error.value = ''
}

async function send(dry) {
  if (!file.value) return
  if (!dry && mode.value === 'replace' && !(await confirmBox(t('backup.confirmReplace'), true))) return
  busy.value = true
  error.value = ''
  try {
    const body = await file.value.text()
    const q = `mode=${mode.value}&traffic=${keepTraffic.value ? 1 : 0}&dry=${dry ? 1 : 0}`
    result.value = await api('POST', `backup/restore?${q}`, body, { raw: true })
    if (!dry) toast(t('backup.done'))
  } catch (e) {
    error.value = errText(e)
    if (e.data?.result) result.value = e.data.result
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="grid g2">
    <div class="card">
      <h2 style="margin-bottom: 0.5rem">{{ t('backup.download') }}</h2>
      <p class="muted">{{ t('backup.downloadHint') }}</p>
      <a class="btn primary" :href="base + 'api/backup'" download style="background: var(--accent); color: #fff; border-color: var(--accent)">
        ⬇ {{ t('backup.download') }}
      </a>
    </div>

    <div class="card">
      <h2 style="margin-bottom: 0.75rem">{{ t('backup.restore') }}</h2>
      <label class="field"><span>{{ t('backup.choose') }}</span>
        <input type="file" accept=".json,application/json" @change="pick" />
      </label>
      <label class="field"><span>{{ t('backup.mode') }}</span>
        <select v-model="mode" @change="result = null">
          <option value="merge">{{ t('backup.merge') }}</option>
          <option value="replace">{{ t('backup.replace') }}</option>
        </select>
      </label>
      <label class="check"><input type="checkbox" v-model="keepTraffic" /> {{ t('backup.keepTraffic') }}</label>
      <p v-if="error" class="form-error">{{ error }}</p>

      <div v-if="result" class="alert info">
        <b>{{ t('backup.result') }}:</b>
        <span class="num"> {{ result.added }}</span> {{ t('backup.added') }} ·
        <span class="num">{{ result.skipped }}</span> {{ t('backup.skipped') }}
        <template v-if="result.mode === 'replace'"> · <span class="num">{{ result.replaced }}</span> {{ t('backup.replaced') }}</template>
        <div v-if="result.problems?.length" style="margin-top: 0.5rem">
          <div class="muted small">{{ t('backup.problems') }}:</div>
          <div v-for="(p, i) in result.problems" :key="i" class="small mono">{{ p }}</div>
        </div>
        <div v-if="result.auto_backup" class="small muted" style="margin-top: 0.5rem">
          {{ t('backup.autosave') }} <code>{{ result.auto_backup }}</code>
        </div>
      </div>

      <div class="row">
        <button :disabled="!file || busy" @click="send(true)">{{ t('backup.preview') }}</button>
        <button class="primary" :disabled="!file || busy || !result || !result.dry_run" @click="send(false)">{{ t('backup.apply') }}</button>
      </div>
    </div>
  </div>
</template>
