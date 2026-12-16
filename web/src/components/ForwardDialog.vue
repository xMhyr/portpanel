<script setup>
import { reactive, ref } from 'vue'
import { t, errText } from '../i18n.js'
import { post, put } from '../api.js'
import { confirmBox } from '../ui.js'

const props = defineProps({ forward: Object })
const emit = defineEmits(['close', 'saved'])

const f = reactive(props.forward
  ? { ...props.forward }
  : { name: '', protocol: 'both', listen_port: null, target_ip: '', target_port: null, enabled: true, note: '' })
const error = ref('')
const busy = ref(false)

async function save(force = false) {
  error.value = ''
  busy.value = true
  const body = { ...f, listen_port: Number(f.listen_port), target_port: Number(f.target_port) }
  const q = force ? '?force=1' : ''
  try {
    const out = props.forward ? await put(`forwards/${f.id}${q}`, body) : await post(`forwards${q}`, body)
    emit('saved', out)
  } catch (e) {
    if (e.code === 'port_in_use' && !force) {
      busy.value = false
      if (await confirmBox(t('fw.forceQ', { msg: errText(e) }), true)) return save(true)
      return
    }
    error.value = errText(e)
  } finally {
    busy.value = false
  }
}

function copyPort() {
  if (!f.target_port && f.listen_port) f.target_port = f.listen_port
}
</script>

<template>
  <div class="overlay" @click.self="emit('close')">
    <form class="modal" @submit.prevent="save()">
      <header>
        <h2>{{ forward ? t('fw.edit') : t('fw.add') }}</h2>
        <button type="button" class="ghost icon" @click="emit('close')">✕</button>
      </header>
      <div class="body" style="white-space: normal">
        <p v-if="error" class="form-error">{{ error }}</p>
        <label class="field"><span>{{ t('fw.name') }}</span>
          <input v-model="f.name" maxlength="64" />
        </label>
        <div class="fields2">
          <label class="field"><span>{{ t('fw.protocol') }}</span>
            <select v-model="f.protocol">
              <option value="both">{{ t('fw.both') }}</option>
              <option value="tcp">TCP</option>
              <option value="udp">UDP</option>
            </select>
          </label>
          <label class="field"><span>{{ t('fw.listen') }}</span>
            <input v-model="f.listen_port" class="ltr" type="number" min="1" max="65535" required @blur="copyPort" />
          </label>
          <label class="field"><span>{{ t('fw.targetIp') }}</span>
            <input v-model.trim="f.target_ip" class="ltr" required placeholder="203.0.113.10" inputmode="decimal" />
          </label>
          <label class="field"><span>{{ t('fw.targetPort') }}</span>
            <input v-model="f.target_port" class="ltr" type="number" min="1" max="65535" required />
          </label>
        </div>
        <label class="field"><span>{{ t('fw.note') }}</span>
          <textarea v-model="f.note" rows="2" maxlength="500"></textarea>
        </label>
        <label class="check"><input type="checkbox" v-model="f.enabled" /> {{ t('common.enabled') }}</label>
      </div>
      <footer>
        <button type="button" @click="emit('close')">{{ t('common.cancel') }}</button>
        <button class="primary" type="submit" :disabled="busy">{{ t('common.save') }}</button>
      </footer>
    </form>
  </div>
</template>
