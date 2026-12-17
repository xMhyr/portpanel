<script setup>
// CPU use over the last 90 seconds: one series, 0-100%, same marks as the traffic chart.
import { onMounted, onBeforeUnmount, ref, watch } from 'vue'
import uPlot from 'uplot'
import { history } from '../live.js'
import { prefs } from '../format.js'
import { t, i18n } from '../i18n.js'

const el = ref(null)
const tip = ref({ show: false, x: 0, time: '', v: 0, flip: false })
let plot = null
let ro = null
const H = 120

const css = (n) => getComputedStyle(document.documentElement).getPropertyValue(n).trim()
const clock = (s) => new Date(s * 1000).toLocaleTimeString('en-GB', { hour12: false })

function build() {
  plot?.destroy()
  const grid = { stroke: css('--rule'), width: 1 }
  const axis = { stroke: css('--muted'), grid, ticks: { show: false }, font: '11.5px Estedad, system-ui', gap: 6 }
  const ink = css('--ink-2'), surface = css('--panel')
  plot = new uPlot({
    width: el.value.clientWidth,
    height: H,
    padding: [8, 6, 0, 0],
    legend: { show: false },
    cursor: {
      y: false,
      drag: { x: false, y: false },
      points: { size: 9, width: 2, stroke: () => surface, fill: () => ink },
    },
    scales: { x: { time: true }, y: { range: [0, 100] } },
    axes: [
      { ...axis, space: 90, values: (u, ticks) => ticks.map(clock) },
      { ...axis, size: 48, splits: () => [0, 50, 100], values: (u, ticks) => ticks.map((v) => v + '%') },
    ],
    series: [{}, { label: t('dash.cpu'), stroke: ink, width: 2, fill: ink + '1a', points: { show: false }, spanGaps: true }],
    hooks: {
      setCursor: [(u) => {
        const i = u.cursor.idx
        if (i == null || u.cursor.left < 0 || u.data[1][i] == null) { tip.value.show = false; return }
        const x = u.cursor.left + u.bbox.left / devicePixelRatio
        tip.value = { show: true, x, flip: x > u.width * 0.6, time: clock(u.data[0][i]), v: u.data[1][i] }
      }],
    },
  }, [history.t, history.cpu], el.value)
}

onMounted(() => {
  build()
  ro = new ResizeObserver(() => plot?.setSize({ width: el.value.clientWidth, height: H }))
  ro.observe(el.value)
})
onBeforeUnmount(() => { ro?.disconnect(); plot?.destroy() })

watch(() => history.version.n, () => plot?.setData([history.t, history.cpu]))
watch(() => [prefs.theme, i18n.lang], () => requestAnimationFrame(build))
</script>

<template>
  <div class="chart-wrap cpu-chart" dir="ltr" @mouseleave="tip.show = false">
    <div ref="el" class="chart" style="height: 120px" role="img" :aria-label="t('dash.cpuChart')"></div>
    <div v-if="tip.show" class="chart-tip" :style="tip.flip ? { right: `calc(100% - ${tip.x - 12}px)` } : { left: tip.x + 12 + 'px' }"
      :dir="i18n.lang === 'fa' ? 'rtl' : 'ltr'">
      <div class="t num">{{ tip.time }}</div>
      <div>{{ t('dash.cpu') }} <b class="num">{{ tip.v.toFixed(0) }}%</b></div>
    </div>
  </div>
</template>
