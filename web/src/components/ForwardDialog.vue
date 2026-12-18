<script setup>
import { reactive, ref, onMounted } from 'vue'
import { t, errText } from '../i18n.js'
import { post, put } from '../api.js'
import { confirmBox } from '../ui.js'
import Route from './Route.vue'
import Icon from './Icon.vue'

const props = defineProps({ forward: Object, kinds: { type: Array, default: () => [] } })
// common types, plus every type already in use
const kindChoices = [...new Set(['Reality Vision', 'Reality', 'XHTTP Reality', 'TCP HTTP', 'WS TLS', 'gRPC', ...props.kinds])]
const emit = defineEmits(['close', 'saved'])

const f = reactive(props.forward
  ? { ...props.forward }
  : { name: '', kind: '', protocol: 'both', listen_port: '', target_ip: '', target_port: '', enabled: true, note: '' })
const error = ref('')
const badField = ref('')
const busy = ref(false)
const first = ref(null)
onMounted(() => first.value?.focus())

const fieldOf = { bad_listen_port: 'listen', port_taken: 'listen', port_in_use: 'listen', panel_port: 'listen', bad_target_ip: 'ip', bad_target_port: 'tport' }

async function save(force = false) {
  error.value = ''
  badField.value = ''
  busy.value = true
  const body = { ...f, listen_port: Number(f.listen_port), target_port: Number(f.target_port) }
  const q = force ? '?force=1' : ''
  try {
    const out = props.forward ? await put(`forwards/${f.id}${q}`, body) : await post(`forwards${q}`, body)
    emit('saved', out, !props.forward)
  } catch (e) {
    if (e.code === 'port_in_use' && !force) {
      busy.value = false
      if (await confirmBox(t('fw.forceQ', { msg: errText(e) }), { danger: true })) return save(true)
      return
    }
    error.value = errText(e)
    badField.value = fieldOf[e.code] || ''
  } finally {
    busy.value = false
  }
}

// most forwards keep the same port on both sides
function copyPort() {
  if (!f.target_port && f.listen_port) f.target_port = f.listen_port
}
</script>

<template>
  <div class="scrim" @click.self="emit('close')" @keydown.esc="emit('close')">
    <form class="dialog" role="dialog" aria-modal="true" aria-labelledby="fw-title" @submit.prevent="save()">
      <header>
        <h2 id="fw-title">{{ forward ? t('fw.edit') : t('fw.add') }}</h2>
        <button type="button" class="quiet icon" @click="emit('close')" :aria-label="t('common.close')"><Icon name="close" /></button>
      </header>
      <div class="body">
        <div class="preview">
          <Route :port="f.listen_port" :protocol="f.protocol" :ip="f.target_ip" :target-port="f.target_port" :enabled="f.enabled" flowing />
        </div>
        <p v-if="error" class="form-error" role="alert">{{ error }}</p>

        <div class="field">
          <span id="proto-l">{{ t('fw.protocol') }}</span>
          <div class="seg" role="radiogroup" aria-labelledby="proto-l">
            <label><input type="radio" v-model="f.protocol" value="both" />TCP + UDP</label>
            <label><input type="radio" v-model="f.protocol" value="tcp" />TCP</label>
            <label><input type="radio" v-model="f.protocol" value="udp" />UDP</label>
          </div>
        </div>
        <label class="field"><span>{{ t('fw.listen') }}</span>
          <input ref="first" v-model="f.listen_port" class="ltr" type="number" min="1" max="65535" inputmode="numeric" required
            @blur="copyPort" :aria-invalid="badField === 'listen'" />
        </label>
        <div class="fields">
          <label class="field"><span>{{ t('fw.targetIp') }}</span>
            <input v-model.trim="f.target_ip" class="ltr" required placeholder="203.0.113.10" inputmode="decimal"
              autocomplete="off" spellcheck="false" :aria-invalid="badField === 'ip'" />
          </label>
          <label class="field"><span>{{ t('fw.targetPort') }}</span>
            <input v-model="f.target_port" class="ltr" type="number" min="1" max="65535" inputmode="numeric" required
              :aria-invalid="badField === 'tport'" />
          </label>
        </div>
        <div class="fields">
          <label class="field"><span>{{ t('fw.name') }}</span>
            <input v-model="f.name" maxlength="64" :placeholder="t('fw.namePh')" />
          </label>
          <label class="field"><span>{{ t('fw.kind') }}</span>
            <input v-model="f.kind" class="ltr" maxlength="32" list="kind-list" :placeholder="t('fw.kindPh')" autocomplete="off" />
            <datalist id="kind-list"><option v-for="k in kindChoices" :key="k" :value="k" /></datalist>
          </label>
        </div>
        <label class="field"><span>{{ t('fw.note') }}</span>
          <textarea v-model="f.note" rows="2" maxlength="500"></textarea>
        </label>
        <label class="check"><input type="checkbox" v-model="f.enabled" />{{ t('fw.enable') }}</label>
      </div>
      <footer>
        <button type="button" @click="emit('close')">{{ t('common.cancel') }}</button>
        <button class="ink" type="submit" :disabled="busy">{{ forward ? t('common.save') : t('fw.add') }}</button>
      </footer>
    </form>
  </div>
</template>
