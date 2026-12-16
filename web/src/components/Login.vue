<script setup>
import { ref } from 'vue'
import { t, i18n, setLang, errText } from '../i18n.js'
import { post } from '../api.js'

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
    <form class="card login" @submit.prevent="submit">
      <div class="brand"><span class="logo">⇄</span>{{ t('app') }}</div>
      <p v-if="error" class="form-error">{{ error }}</p>
      <label class="field"><span>{{ t('login.user') }}</span>
        <input v-model="username" class="ltr" autocomplete="username" autofocus required />
      </label>
      <label class="field"><span>{{ t('login.pass') }}</span>
        <input v-model="password" class="ltr" type="password" autocomplete="current-password" required />
      </label>
      <div class="row">
        <button class="primary" :disabled="busy" type="submit">{{ t('login.submit') }}</button>
        <span class="spacer"></span>
        <button type="button" class="ghost" @click="setLang(i18n.lang === 'fa' ? 'en' : 'fa')">
          {{ i18n.lang === 'fa' ? 'English' : 'فارسی' }}
        </button>
      </div>
    </form>
  </div>
</template>
