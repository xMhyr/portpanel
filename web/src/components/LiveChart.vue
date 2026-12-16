<script setup>
// Live network speed chart (uPlot: tiny and fast, canvas based).
import { onMounted, onBeforeUnmount, ref, watch } from 'vue'
import uPlot from 'uplot'
import { history } from '../live.js'
import { rate, prefs } from '../format.js'
import { t, i18n } from '../i18n.js'

const el = ref(null)
let plot = null
let ro = null

function css(name) { return getComputedStyle(document.documentElement).getPropertyValue(name).trim() }

function build() {
  plot?.destroy()
  const grid = { stroke: css('--border'), width: 1 }
  const axis = { stroke: css('--muted'), grid, ticks: { show: false }, font: '11px Vazirmatn, system-ui' }
  plot = new uPlot({
    width: el.value.clientWidth,
    height: 220,
    padding: [8, 8, 0, 0],
    cursor: { drag: { x: false, y: false } },
    legend: { show: false },
    scales: { x: { time: true }, y: { range: (u, min, max) => [0, Math.max(max * 1.15, 1024)] } },
    axes: [
      { ...axis, values: (u, ticks) => ticks.map((v) => new Date(v * 1000).toLocaleTimeString('en-GB')), space: 80 },
      { ...axis, size: 80, values: (u, ticks) => ticks.map((v) => rate(v)) },
    ],
    series: [
      {},
      { label: t('common.upload'), stroke: css('--up'), width: 2, fill: css('--up') + '22', points: { show: false } },
      { label: t('common.download'), stroke: css('--down'), width: 2, fill: css('--down') + '22', points: { show: false } },
    ],
  }, [history.t, history.tx, history.rx], el.value)
}

onMounted(() => {
  build()
  ro = new ResizeObserver(() => plot?.setSize({ width: el.value.clientWidth, height: 220 }))
  ro.observe(el.value)
})
onBeforeUnmount(() => { ro?.disconnect(); plot?.destroy() })

watch(() => history.version.n, () => plot?.setData([history.t, history.tx, history.rx]))
watch(() => [prefs.theme, prefs.rateUnit, i18n.lang], () => requestAnimationFrame(build))
</script>

<template>
  <div ref="el" class="chart" dir="ltr"></div>
</template>
