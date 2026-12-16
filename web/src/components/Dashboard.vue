<script setup>
import { computed, ref, onMounted } from 'vue'
import { t, i18n } from '../i18n.js'
import { get, post } from '../api.js'
import { live } from '../live.js'
import { rate, bytes, duration, date, pct } from '../format.js'
import { confirmBox, toast, toastErr } from '../ui.js'
import LiveChart from './LiveChart.vue'

defineProps({ info: Object })
const fwds = ref([])
onMounted(async () => { try { fwds.value = await get('forwards') } catch {} })

const s = computed(() => live.value?.sys || null)
const net = computed(() => live.value?.net || [0, 0, 0, 0])
const fwt = computed(() => live.value?.fw_total || [0, 0, 0, 0])
const activeCount = computed(() => fwds.value.filter((f) => f.enabled).length)

const level = (p) => (p >= 90 ? 'crit' : p >= 70 ? 'hot' : '')

async function resetServer() {
  if (!(await confirmBox(t('dash.resetServer') + '?', true))) return
  try { await post('traffic/reset-server'); toast(t('set.saved')) } catch (e) { toastErr(e) }
}
async function resetForwards() {
  if (!(await confirmBox(t('dash.resetForwards') + '?', true))) return
  try { await post('traffic/reset-forwards'); toast(t('set.saved')) } catch (e) { toastErr(e) }
}
</script>

<template>
  <div class="grid g4" style="margin-bottom: 1rem">
    <div class="card stat">
      <div class="label">{{ t('dash.cpu') }}</div>
      <div class="value num">{{ s ? s.cpu.toFixed(1) : '–' }}%</div>
      <div class="sub">{{ info?.host?.cores }} cores · <span class="num">{{ t('dash.load') }} {{ s ? s.load.map((x) => x.toFixed(2)).join(' ') : '' }}</span></div>
      <div class="bar" :class="level(s?.cpu || 0)"><span :style="{ width: (s?.cpu || 0) + '%' }"></span></div>
    </div>
    <div class="card stat">
      <div class="label">{{ t('dash.ram') }}</div>
      <div class="value num">{{ s ? pct(s.mem_used, s.mem_total).toFixed(0) : '–' }}%</div>
      <div class="sub num">{{ s ? bytes(s.mem_used) + ' / ' + bytes(s.mem_total) : '' }}</div>
      <div class="bar" :class="level(pct(s?.mem_used, s?.mem_total))"><span :style="{ width: pct(s?.mem_used, s?.mem_total) + '%' }"></span></div>
    </div>
    <div class="card stat">
      <div class="label">{{ t('dash.disk') }}</div>
      <div class="value num">{{ s ? pct(s.disk_used, s.disk_total).toFixed(0) : '–' }}%</div>
      <div class="sub num">{{ s ? bytes(s.disk_used) + ' / ' + bytes(s.disk_total) : '' }}</div>
      <div class="bar" :class="level(pct(s?.disk_used, s?.disk_total))"><span :style="{ width: pct(s?.disk_used, s?.disk_total) + '%' }"></span></div>
    </div>
    <div class="card stat">
      <div class="label">{{ t('dash.uptime') }}</div>
      <div class="value">{{ s ? duration(s.uptime, i18n.lang) : '–' }}</div>
      <div class="sub">
        {{ t('dash.conns') }}: <span class="num">TCP {{ s?.tcp ?? '–' }} · UDP {{ s?.udp ?? '–' }}</span>
      </div>
      <div class="sub" v-if="s?.swap_total">{{ t('dash.swap') }}: <span class="num">{{ bytes(s.swap_used) }} / {{ bytes(s.swap_total) }}</span></div>
    </div>
  </div>

  <div class="card" style="margin-bottom: 1rem">
    <div class="card-head">
      <h2>{{ t('dash.netLive') }}</h2>
      <div class="updown">
        <span class="u num">↑ {{ rate(net[0]) }}</span>
        <span class="d num">↓ {{ rate(net[1]) }}</span>
      </div>
    </div>
    <LiveChart />
  </div>

  <div class="grid g2">
    <div class="card">
      <div class="card-head">
        <h2>{{ t('dash.serverTotal') }}</h2>
        <button class="ghost small" @click="resetServer">{{ t('common.reset') }}</button>
      </div>
      <div class="updown">
        <div><div class="muted small">{{ t('common.upload') }}</div><div class="big u num">{{ bytes(net[2]) }}</div></div>
        <div><div class="muted small">{{ t('common.download') }}</div><div class="big d num">{{ bytes(net[3]) }}</div></div>
        <div><div class="muted small">{{ t('common.total') }}</div><div class="big num">{{ bytes(net[2] + net[3]) }}</div></div>
      </div>
      <div class="muted small" style="margin-top: 0.5rem" v-if="live?.net_from">{{ t('common.since') }} {{ date(live.net_from, i18n.lang) }}</div>
    </div>
    <div class="card">
      <div class="card-head">
        <h2>{{ t('dash.fwTotal') }}</h2>
        <button class="ghost small" @click="resetForwards">{{ t('common.reset') }}</button>
      </div>
      <div class="updown">
        <div><div class="muted small">{{ t('common.upload') }}</div><div class="big u num">{{ bytes(fwt[2]) }}</div><div class="small num u">{{ rate(fwt[0]) }}</div></div>
        <div><div class="muted small">{{ t('common.download') }}</div><div class="big d num">{{ bytes(fwt[3]) }}</div><div class="small num d">{{ rate(fwt[1]) }}</div></div>
        <div><div class="muted small">{{ t('dash.fwCount') }}</div><div class="big num">{{ activeCount }} / {{ fwds.length }}</div><div class="small muted">{{ t('dash.active') }}</div></div>
      </div>
    </div>
  </div>

  <p class="muted small" style="margin-top: 1rem" v-if="info">
    {{ t('dash.host') }}: {{ info.host.hostname }} · {{ info.host.os }} · <span class="num">{{ info.host.kernel }}</span> · {{ info.host.arch }}
    · PortPanel <span class="num">{{ info.version }}</span>
  </p>
</template>
