<script setup>
import { ref } from 'vue'
import { t, i18n, setLang, errText } from '../i18n.js'
import { post } from '../api.js'
import Wordmark from './Wordmark.vue'

const emit = defineEmits(['done'])
const username = ref('')
const password = ref('')
const error = ref('')
const busy = ref(false)

async function submit() {
  busy.value = true
  error.value = ''
  try {
    await post('login', { username: username.value, password: password.value })
    emit('done')
  } catch (e) {
    error.value = errText(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="login-wrap">
    <form class="panel login" @submit.prevent="submit">
      <Wordmark />
      <p>{{ t('login.intro') }}</p>
      <p v-if="error" class="form-error" role="alert">{{ error }}</p>
      <label class="field"><span>{{ t('login.user') }}</span>
        <input v-model="username" class="ltr" autocomplete="username" autocapitalize="off" spellcheck="false" autofocus required />
      </label>
      <label class="field"><span>{{ t('login.pass') }}</span>
        <input v-model="password" class="ltr" type="password" autocomplete="current-password" required />
      </label>
      <div class="row">
        <button class="ink" :disabled="busy" type="submit">{{ t('login.submit') }}</button>
        <button type="button" class="quiet" @click="setLang(i18n.lang === 'fa' ? 'en' : 'fa')" :lang="i18n.lang === 'fa' ? 'en' : 'fa'">
          {{ t('bar.lang') }}
        </button>
      </div>
    </form>
  </div>
</template>
