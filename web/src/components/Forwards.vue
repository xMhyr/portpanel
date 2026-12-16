<script setup>
import { ref, computed, onMounted } from 'vue'
import { t, errText } from '../i18n.js'
import { get, post, del } from '../api.js'
import { fw } from '../live.js'
import { rate, bytes } from '../format.js'
import { confirmBox, toast, toastErr } from '../ui.js'
import ForwardDialog from './ForwardDialog.vue'

const list = ref([])
const loading = ref(true)
const q = ref('')
const editing = ref(null) // null = closed, {} = new, forward = edit
const busy = ref({})

async function load() {
  try { list.value = await get('forwards') } catch (e) { toastErr(e) } finally { loading.value = false }
}
onMounted(load)

const shown = computed(() => {
  const s = q.value.trim().toLowerCase()
  if (!s) return list.value
  return list.value.filter((f) =>
    [f.name, f.note, f.target_ip, String(f.listen_port), String(f.target_port)].some((x) => x?.toLowerCase().includes(s)))
})

// live values fall back to the stored totals until the first frame arrives
const up = (f) => fw(f.id)?.[2] ?? f.upload
const down = (f) => fw(f.id)?.[3] ?? f.download
const label = (f) => f.name || `${f.protocol.toUpperCase()} ${f.listen_port}`

function replace(out) {
  const i = list.value.findIndex((x) => x.id === out.id)
  if (i >= 0) list.value[i] = out
  else list.value.push(out)
}

async function toggle(f, force = false) {
  busy.value[f.id] = true
  try {
    replace(await post(`forwards/${f.id}/${f.enabled ? 'disable' : 'enable'}${force ? '?force=1' : ''}`))
  } catch (e) {
    if (e.code === 'port_in_use' && !force) {
      busy.value[f.id] = false
      if (await confirmBox(t('fw.forceQ', { msg: errText(e) }), true)) return toggle(f, true)
      return
    }
    toastErr(e)
  } finally {
    busy.value[f.id] = false
  }
}

async function remove(f) {
  if (!(await confirmBox(t('fw.confirmDelete', { name: label(f) }), true))) return
  try {
    await del(`forwards/${f.id}`)
    list.value = list.value.filter((x) => x.id !== f.id)
  } catch (e) { toastErr(e) }
}

async function resetTraffic(f) {
  if (!(await confirmBox(t('fw.confirmReset', { name: label(f) }), true))) return
  try { await post(`forwards/${f.id}/reset`); f.upload = 0; f.download = 0; toast(t('set.saved')) } catch (e) { toastErr(e) }
}

function saved(out) {
  replace(out)
  editing.value = null
  toast(t('set.saved'))
}
</script>

<template>
  <div class="page-head">
    <h2>{{ t('fw.title') }}</h2>
    <div class="row">
      <input v-model="q" :placeholder="t('common.search')" style="width: 220px" />
      <button class="primary" @click="editing = {}">+ {{ t('fw.add') }}</button>
    </div>
  </div>

  <div class="card" style="padding: 0.25rem 0.5rem">
    <div v-if="loading" class="empty">{{ t('common.loading') }}</div>
    <div v-else-if="!list.length" class="empty">{{ t('fw.empty') }}</div>
    <div v-else class="table-wrap">
      <table>
        <thead>
          <tr>
            <th>{{ t('fw.status') }}</th>
            <th>{{ t('fw.name') }}</th>
            <th>{{ t('fw.protocol') }}</th>
            <th>{{ t('fw.listen') }}</th>
            <th>{{ t('fw.target') }}</th>
            <th>{{ t('fw.speed') }}</th>
            <th>{{ t('fw.usage') }}</th>
            <th class="hide-sm">{{ t('common.total') }}</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="f in shown" :key="f.id" :class="{ off: !f.enabled }">
            <td>
              <label class="switch" :title="f.enabled ? t('common.enabled') : t('common.disabled')">
                <input type="checkbox" :checked="f.enabled" :disabled="busy[f.id]" @click.prevent="toggle(f)" />
                <span></span>
              </label>
            </td>
            <td>
              <div>{{ f.name || '—' }}</div>
              <div v-if="f.note" class="muted small" style="max-width: 220px; overflow: hidden; text-overflow: ellipsis">{{ f.note }}</div>
            </td>
            <td><span class="badge" :class="f.protocol">{{ f.protocol === 'both' ? t('fw.both') : f.protocol.toUpperCase() }}</span></td>
            <td class="num"><b>{{ f.listen_port }}</b></td>
            <td class="mono">{{ f.target_ip }}:{{ f.target_port }}</td>
            <td>
              <div class="cell-2 num">
                <span class="u">↑ {{ rate(fw(f.id)?.[0]) }}</span>
                <span class="d">↓ {{ rate(fw(f.id)?.[1]) }}</span>
              </div>
            </td>
            <td>
              <div class="cell-2 num">
                <span class="u">↑ {{ bytes(up(f)) }}</span>
                <span class="d">↓ {{ bytes(down(f)) }}</span>
              </div>
            </td>
            <td class="num hide-sm">{{ bytes(up(f) + down(f)) }}</td>
            <td>
              <div class="row" style="flex-wrap: nowrap; gap: 0.15rem">
                <button class="ghost" @click="editing = f">{{ t('common.edit') }}</button>
                <button class="ghost" @click="resetTraffic(f)" :title="t('fw.resetTraffic')">⟲</button>
                <button class="ghost danger" @click="remove(f)">{{ t('common.delete') }}</button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>

  <ForwardDialog v-if="editing" :forward="editing.id ? editing : null" @close="editing = null" @saved="saved" />
</template>
