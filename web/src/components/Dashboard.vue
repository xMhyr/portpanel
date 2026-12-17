<script setup>
import { computed, ref, onMounted } from 'vue'
import { t, i18n } from '../i18n.js'
import { get, post } from '../api.js'
import { live } from '../live.js'
import { rate, rateParts, bytes, duration, date, pct } from '../format.js'
import { confirmBox, toast, toastErr } from '../ui.js'
import LiveChart from './LiveChart.vue'
import CpuChart from './CpuChart.vue'
import Route from './Route.vue'

const props = defineProps({ info: Object })
const fwds = ref([])
onMounted(async () => { try { fwds.value = await get('forwards') } catch {} })

const s = computed(() => live.value?.sys || null)
const net = computed(() => live.value?.net || [0, 0, 0, 0])
const fwt = computed(() => live.value?.fw_total || [0, 0, 0, 0])
const upNow = computed(() => rateParts(net.value[0]))
const downNow = computed(() => rateParts(net.value[1]))

const meters = computed(() => {
  const x = s.value
  if (!x) return []
  const m = [
    { name: t('dash.cpu'), p: x.cpu, detail: props.info ? t('dash.cores', { n: props.info.host.cores }) : '' },
    ...(x.conns_max ? [{ name: t('dash.connsShort'), p: pct(x.conns, x.conns_max), ltr: true, detail: `${count(x.conns)} / ${count(x.conns_max)}`, title: t('dash.connsHint') }] : []),
    { name: t('dash.ram'), p: pct(x.mem_used, x.mem_total), ltr: true, detail: `${bytes(x.mem_used)} / ${bytes(x.mem_total)}` },
    { name: t('dash.disk'), p: pct(x.disk_used, x.disk_total), ltr: true, detail: `${bytes(x.disk_used)} / ${bytes(x.disk_total)}` },
  ]
  if (x.swap_total) m.push({ name: t('dash.swap'), p: pct(x.swap_used, x.swap_total), ltr: true, detail: `${bytes(x.swap_used)} / ${bytes(x.swap_total)}` })
  return m
})
const count = (n) => n.toLocaleString('en-US')
const level = (p) => (p >= 90 ? 'crit' : p >= 75 ? 'warn' : '')

// forwards ranked by what is passing right now
const busiest = computed(() => {
  const fw = live.value?.fw || {}
  return fwds.value
    .filter((f) => f.enabled)
    .map((f) => ({ f, v: fw[f.id] || [0, 0, 0, 0] }))
    .filter((x) => x.v[0] + x.v[1] > 0)
    .sort((a, b) => b.v[0] + b.v[1] - (a.v[0] + a.v[1]))
    .slice(0, 5)
})

async function resetServer() {
  if (!(await confirmBox(t('dash.resetServerQ'), { danger: true, action: t('common.reset') }))) return
  try { await post('traffic/reset-server'); toast(t('dash.resetDone')) } catch (e) { toastErr(e) }
}
async function resetForwards() {
  if (!(await confirmBox(t('dash.resetForwardsQ'), { danger: true, action: t('common.reset') }))) return
  try { await post('traffic/reset-forwards'); toast(t('dash.resetDone')) } catch (e) { toastErr(e) }
}
</script>

<template>
  <div class="stack">
    <section class="panel">
      <div class="panel-head">
        <h2>{{ t('dash.throughput') }}</h2>
        <span class="muted small">{{ t('dash.window') }}</span>
      </div>
      <div class="panel-body">
        <div class="readouts">
          <div class="readout">
            <div class="label"><i class="key up"></i>{{ t('common.upload') }}</div>
            <div class="value num">{{ upNow[0] }}<small>{{ upNow[1] }}</small></div>
          </div>
          <div class="readout">
            <div class="label"><i class="key down"></i>{{ t('common.download') }}</div>
            <div class="value num">{{ downNow[0] }}<small>{{ downNow[1] }}</small></div>
          </div>
        </div>
        <LiveChart />
      </div>
    </section>

    <div class="split">
      <section class="panel">
        <div class="panel-head">
          <h2>{{ t('dash.host') }}</h2>
          <span class="muted small" v-if="info">{{ info.host.hostname }}</span>
        </div>
        <div class="panel-body">
          <CpuChart />
          <div class="meters" style="margin-top: 18px">
            <div v-for="m in meters" :key="m.name" class="meter" :title="m.title">
              <span class="name">{{ m.name }}</span>
              <div class="track" :class="level(m.p)" role="meter" :aria-label="m.name" aria-valuemin="0" aria-valuemax="100" :aria-valuenow="Math.round(m.p)">
                <b :style="{ width: m.p + '%' }"></b>
              </div>
              <span class="val"><strong class="num">{{ m.p.toFixed(0) }}%</strong><bdi :dir="m.ltr ? 'ltr' : null">{{ m.detail }}</bdi></span>
            </div>
            <div v-if="!meters.length" class="muted">{{ t('common.loading') }}</div>
          </div>
          <dl class="facts">
            <div><dt>{{ t('dash.uptime') }}</dt><dd>{{ s ? duration(s.uptime, i18n.lang) : '—' }}</dd></div>
            <div><dt>{{ t('dash.load') }}</dt><dd class="num tab">{{ s ? s.load.map((x) => x.toFixed(2)).join('  ') : '—' }}</dd></div>
            <div><dt>{{ t('dash.cpuAvg') }}</dt><dd class="num">{{ s ? s.cpu_avg.toFixed(0) + '%' : '—' }}</dd></div>
          </dl>
        </div>
      </section>

      <section class="panel">
        <div class="panel-head"><h2>{{ t('dash.ledger') }}</h2></div>
        <div class="panel-body">
          <table class="ledger tab">
            <thead>
              <tr>
                <th></th>
                <th><span class="th-key"><i class="key up"></i>{{ t('common.upload') }}</span></th>
                <th><span class="th-key"><i class="key down"></i>{{ t('common.download') }}</span></th>
                <th class="hide-sm">{{ t('common.total') }}</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              <tr>
                <td>{{ t('dash.server') }}
                  <span class="since" v-if="live?.net_from">{{ t('common.since', { date: date(live.net_from, i18n.lang) }) }}</span>
                </td>
                <td class="num">{{ bytes(net[2]) }}</td>
                <td class="num">{{ bytes(net[3]) }}</td>
                <td class="num hide-sm">{{ bytes(net[2] + net[3]) }}</td>
                <td class="act"><button class="quiet small" @click="resetServer">{{ t('common.reset') }}</button></td>
              </tr>
              <tr>
                <td>{{ t('dash.forwards') }}</td>
                <td class="num">{{ bytes(fwt[2]) }}</td>
                <td class="num">{{ bytes(fwt[3]) }}</td>
                <td class="num hide-sm">{{ bytes(fwt[2] + fwt[3]) }}</td>
                <td class="act"><button class="quiet small" @click="resetForwards">{{ t('common.reset') }}</button></td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
    </div>

    <section class="panel">
      <div class="panel-head">
        <h2>{{ t('dash.busiest') }}</h2>
        <a href="#/forwards" class="muted small">{{ t('dash.seeAll') }}</a>
      </div>
      <div class="panel-body">
        <div v-if="!busiest.length" class="muted">{{ t('dash.busyEmpty') }}</div>
        <div v-else class="busy">
          <div v-for="{ f, v } in busiest" :key="f.id" class="busy-row">
            <Route :port="f.listen_port" :protocol="f.protocol" :ip="f.target_ip" :target-port="f.target_port" flowing />
            <span class="pair num tab"><span><i class="key up"></i>{{ rate(v[0]) }}</span></span>
            <span class="pair num tab"><span><i class="key down"></i>{{ rate(v[1]) }}</span></span>
          </div>
        </div>
      </div>
    </section>

    <p v-if="info" class="muted small">
      {{ info.host.os }}<span class="num" v-if="info.host.kernel"> ({{ info.host.kernel }})</span>. {{ t('dash.version') }} <span class="num">{{ info.version }}</span>
    </p>
  </div>
</template>
