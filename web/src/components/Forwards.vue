<script setup>
import { ref, computed, onMounted, watch } from 'vue'
import { t, errText } from '../i18n.js'
import { get, post, del } from '../api.js'
import { fw } from '../live.js'
import { rate, bytes } from '../format.js'
import { confirmBox, toast, toastErr } from '../ui.js'
import ForwardDialog from './ForwardDialog.vue'
import Route from './Route.vue'
import Icon from './Icon.vue'

const list = ref([])
const loading = ref(true)
const q = ref('')
const kind = ref('') // '' = every type
const kinds = computed(() => [...new Set(list.value.map((f) => f.kind).filter(Boolean))].sort())
const sort = ref(localStorage.getItem('pp_sort') || 'port')
watch(sort, (v) => localStorage.setItem('pp_sort', v))
const editing = ref(null) // null = closed, {} = new, forward = edit
const busy = ref({})

async function load() {
  try { list.value = await get('forwards') } catch (e) { toastErr(e) } finally { loading.value = false }
}
onMounted(load)

// live values fall back to the stored totals until the first frame arrives
const live = (f) => fw(f.id) || [0, 0, f.upload, f.download]
const speed = (f) => live(f)[0] + live(f)[1]
const used = (f) => live(f)[2] + live(f)[3]

const shown = computed(() => {
  const s = q.value.trim().toLowerCase()
  let out = list.value
  if (kind.value) out = out.filter((f) => f.kind === kind.value)
  if (s) {
    out = out.filter((f) =>
      [f.name, f.kind, f.note, f.target_ip, String(f.listen_port), String(f.target_port)].some((x) => x?.toLowerCase().includes(s)))
  }
  const by = {
    port: (a, b) => a.listen_port - b.listen_port,
    name: (a, b) => (a.name || '￿').localeCompare(b.name || '￿'),
    speed: (a, b) => speed(b) - speed(a),
    usage: (a, b) => used(b) - used(a),
  }[sort.value]
  return [...out].sort(by)
})

function replace(out) {
  const i = list.value.findIndex((x) => x.id === out.id)
  if (i >= 0) list.value[i] = out
  else list.value.push(out)
}

async function toggle(f, force = false) {
  busy.value[f.id] = true
  try {
    const out = await post(`forwards/${f.id}/${f.enabled ? 'disable' : 'enable'}${force ? '?force=1' : ''}`)
    replace(out)
    toast(out.enabled ? t('fw.on') : t('fw.off'))
  } catch (e) {
    if (e.code === 'port_in_use' && !force) {
      busy.value[f.id] = false
      if (await confirmBox(t('fw.forceQ', { msg: errText(e) }), { danger: true })) return toggle(f, true)
      return
    }
    toastErr(e)
  } finally {
    busy.value[f.id] = false
  }
}

async function remove(f) {
  if (!(await confirmBox(t('fw.confirmDelete', { port: f.listen_port }), { danger: true, action: t('common.delete') }))) return
  try {
    await del(`forwards/${f.id}`)
    list.value = list.value.filter((x) => x.id !== f.id)
    toast(t('fw.deleted'))
  } catch (e) { toastErr(e) }
}

async function resetTraffic(f) {
  if (!(await confirmBox(t('fw.confirmReset', { port: f.listen_port }), { danger: true, action: t('common.reset') }))) return
  try {
    await post(`forwards/${f.id}/reset`)
    f.upload = 0
    f.download = 0
    toast(t('dash.resetDone'))
  } catch (e) { toastErr(e) }
}

function saved(out, isNew) {
  replace(out)
  editing.value = null
  toast(isNew ? t('fw.added') : t('fw.saved'))
}
</script>

<template>
  <div class="page-head">
    <h1>{{ t('fw.title') }}</h1>
    <template v-if="list.length">
      <div class="search">
        <Icon name="search" />
        <input v-model="q" type="search" :placeholder="t('common.search')" :aria-label="t('common.search')" />
      </div>
      <select v-if="kinds.length" v-model="kind" class="select-inline" :aria-label="t('fw.kind')">
        <option value="">{{ t('fw.allKinds') }}</option>
        <option v-for="k in kinds" :key="k" :value="k">{{ k }}</option>
      </select>
      <select v-model="sort" class="select-inline" :aria-label="t('fw.sort')">
        <option value="port">{{ t('fw.sort') }}: {{ t('fw.sortPort') }}</option>
        <option value="name">{{ t('fw.sort') }}: {{ t('fw.sortName') }}</option>
        <option value="speed">{{ t('fw.sort') }}: {{ t('fw.sortSpeed') }}</option>
        <option value="usage">{{ t('fw.sort') }}: {{ t('fw.sortUsage') }}</option>
      </select>
    </template>
    <button class="ink" @click="editing = {}"><Icon name="plus" />{{ t('fw.add') }}</button>
  </div>

  <section class="panel">
    <div v-if="loading" class="empty muted">{{ t('common.loading') }}</div>

    <div v-else-if="!list.length" class="empty">
      <h2>{{ t('fw.emptyTitle') }}</h2>
      <p>{{ t('fw.emptyText') }}</p>
      <button class="ink" @click="editing = {}"><Icon name="plus" />{{ t('fw.add') }}</button>
    </div>

    <div v-else class="routes">
      <div class="routes-head" aria-hidden="true">
        <span></span>
        <span>{{ t('fw.colRoute') }}</span>
        <span>{{ t('fw.colName') }}</span>
        <span>{{ t('fw.colLive') }}</span>
        <span>{{ t('fw.colUsage') }}</span>
        <span></span>
      </div>
      <div v-if="!shown.length" class="empty muted">{{ t('fw.noMatch', { q }) }}</div>
      <div v-for="f in shown" :key="f.id" class="route-row" :class="{ off: !f.enabled }">
        <label class="switch c-sw">
          <input type="checkbox" :checked="f.enabled" :disabled="busy[f.id]" @click.prevent="toggle(f)"
            :aria-label="t('fw.toggle', { port: f.listen_port })" />
          <span></span>
        </label>
        <Route class="c-route" :port="f.listen_port" :protocol="f.protocol" :ip="f.target_ip" :target-port="f.target_port"
          :enabled="f.enabled" :flowing="speed(f) > 0" />
        <div class="who"><strong v-if="f.name || f.kind">{{ f.name }}<span v-if="f.kind" class="kind" dir="ltr">{{ f.kind }}</span></strong><span v-if="f.note">{{ f.note }}</span></div>
        <div class="pair num tab c-live">
          <span><i class="key up"></i>{{ rate(live(f)[0]) }}</span>
          <span><i class="key down"></i>{{ rate(live(f)[1]) }}</span>
        </div>
        <div class="pair num tab c-usage">
          <span><i class="key up"></i>{{ bytes(live(f)[2]) }}</span>
          <span><i class="key down"></i>{{ bytes(live(f)[3]) }}</span>
        </div>
        <div class="row-actions">
          <button class="quiet icon" @click="editing = f" :aria-label="t('common.edit')" :title="t('common.edit')"><Icon name="edit" /></button>
          <button class="quiet icon" @click="resetTraffic(f)" :aria-label="t('fw.resetTraffic')" :title="t('fw.resetTraffic')"><Icon name="reset" /></button>
          <button class="quiet icon danger" @click="remove(f)" :aria-label="t('common.delete')" :title="t('common.delete')"><Icon name="trash" /></button>
        </div>
      </div>
    </div>
  </section>

  <ForwardDialog v-if="editing" :forward="editing.id ? editing : null" :kinds="kinds" @close="editing = null" @saved="saved" />
</template>
