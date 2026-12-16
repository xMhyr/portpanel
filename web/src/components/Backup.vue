<script setup>
import { ref } from 'vue'
import { t, errText } from '../i18n.js'
import { base, api } from '../api.js'
import { confirmBox, toast } from '../ui.js'
import Icon from './Icon.vue'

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
  if (file.value) send(true) // check right away so the next step is obvious
}

async function send(dry) {
  if (!file.value) return
  if (!dry && mode.value === 'replace' && !(await confirmBox(t('backup.confirmReplace'), { danger: true, action: t('backup.apply') }))) return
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

function changed() {
  result.value = null
  if (file.value) send(true)
}
</script>

<template>
  <div class="page-head"><h1>{{ t('nav.backup') }}</h1></div>
  <div class="split-even">
    <section class="panel">
      <div class="panel-head"><h2>{{ t('backup.download') }}</h2></div>
      <div class="panel-body">
        <p class="muted" style="margin-bottom: 18px">{{ t('backup.downloadHint') }}</p>
        <a class="btn ink" :href="base + 'api/backup'" download><Icon name="download" />{{ t('backup.downloadBtn') }}</a>
      </div>
    </section>

    <section class="panel">
      <div class="panel-head"><h2>{{ t('backup.restore') }}</h2></div>
      <div class="panel-body">
        <label class="field"><span>{{ t('backup.file') }}</span>
          <input type="file" accept=".json,application/json" @change="pick" />
        </label>
        <div class="field">
          <span id="mode-l">{{ t('backup.mode') }}</span>
          <div class="seg" role="radiogroup" aria-labelledby="mode-l">
            <label><input type="radio" v-model="mode" value="merge" @change="changed" />{{ t('backup.merge') }}</label>
            <label><input type="radio" v-model="mode" value="replace" @change="changed" />{{ t('backup.replace') }}</label>
          </div>
          <small>{{ mode === 'merge' ? t('backup.mergeHint') : t('backup.replaceHint') }}</small>
        </div>
        <label class="check"><input type="checkbox" v-model="keepTraffic" @change="changed" />{{ t('backup.keepTraffic') }}</label>

        <p v-if="error" class="form-error" role="alert">{{ error }}</p>
        <div v-if="result" class="alert info" role="status">
          <div>
            <template v-if="result.dry_run">
              <div>{{ t('backup.willAdd', { n: result.added }) }}<template v-if="result.skipped">, {{ t('backup.willSkip', { n: result.skipped }) }}</template>.</div>
              <div v-if="result.mode === 'replace' && result.replaced">{{ t('backup.willRemove', { n: result.replaced }) }}.</div>
            </template>
            <div v-else>{{ t('backup.added', { n: result.added }) }}.</div>
            <template v-if="result.problems?.length">
              <div class="muted small" style="margin-top: 8px">{{ t('backup.problems') }}</div>
              <ul class="problems"><li v-for="(p, i) in result.problems" :key="i" class="ltr">{{ p }}</li></ul>
            </template>
            <div v-if="result.auto_backup" class="small muted" style="margin-top: 8px">
              {{ t('backup.autosave') }} <code class="ltr">{{ result.auto_backup }}</code>
            </div>
          </div>
        </div>

        <button class="ink" :disabled="!file || busy || !result?.dry_run || !result.added" @click="send(false)">
          <Icon name="upload" />{{ t('backup.apply') }}
        </button>
      </div>
    </section>
  </div>
</template>
