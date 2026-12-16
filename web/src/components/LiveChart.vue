<script setup>
// Live whole-server throughput (uPlot: canvas, ~45 KB, cheap to redraw every second).
// Marks follow the dataviz spec: 2px lines, 10% area wash, hairline solid grid,
// crosshair + tooltip on hover, markers with a 2px surface ring.
import { onMounted, onBeforeUnmount, ref, watch } from 'vue'
import uPlot from 'uplot'
import { history } from '../live.js'
import { rate, prefs } from '../format.js'
import { t, i18n } from '../i18n.js'

const el = ref(null)
const tip = ref({ show: false, x: 0, time: '', up: 0, down: 0, flip: false })
let plot = null
let ro = null
const H = 240

const css = (n) => getComputedStyle(document.documentElement).getPropertyValue(n).trim()
const clock = (s) => new Date(s * 1000).toLocaleTimeString('en-GB', { hour12: false })

function build() {
  plot?.destroy()
  const grid = { stroke: css('--rule'), width: 1 }
  const axis = { stroke: css('--muted'), grid, ticks: { show: false }, font: '11.5px Estedad, system-ui', gap: 6 }
  const up = css('--up'), down = css('--down'), surface = css('--panel')
  plot = new uPlot({
    width: el.value.clientWidth,
    height: H,
    padding: [10, 6, 0, 0],
    legend: { show: false },
    cursor: {
      y: false,
      drag: { x: false, y: false },
      points: { size: 9, width: 2, stroke: () => surface, fill: (u, i) => u.series[i].stroke() },
    },
    scales: { x: { time: true }, y: { range: (u, min, max) => [0, Math.max(max * 1.2, 1024)] } },
    axes: [
      { ...axis, space: 90, values: (u, ticks) => ticks.map(clock) },
      { ...axis, size: 78, values: (u, ticks) => ticks.map((v) => rate(v)) },
    ],
    series: [
      {},
      { label: t('common.upload'), stroke: up, width: 2, fill: up + '1a', points: { show: false } },
      { label: t('common.download'), stroke: down, width: 2, fill: down + '1a', points: { show: false } },
    ],
    hooks: {
      setCursor: [(u) => {
        const i = u.cursor.idx
        if (i == null || u.cursor.left < 0) { tip.value.show = false; return }
        const x = u.cursor.left + u.bbox.left / devicePixelRatio
        tip.value = {
          show: true, x, flip: x > u.width * 0.6,
          time: clock(u.data[0][i]), up: u.data[1][i], down: u.data[2][i],
        }
      }],
    },
  }, [history.t, history.tx, history.rx], el.value)
}

onMounted(() => {
  build()
  ro = new ResizeObserver(() => plot?.setSize({ width: el.value.clientWidth, height: H }))
  ro.observe(el.value)
})
onBeforeUnmount(() => { ro?.disconnect(); plot?.destroy() })

watch(() => history.version.n, () => plot?.setData([history.t, history.tx, history.rx]))
watch(() => [prefs.theme, prefs.rateUnit, i18n.lang], () => requestAnimationFrame(build))
</script>

<template>
  <div class="chart-wrap" dir="ltr" @mouseleave="tip.show = false">
    <div ref="el" class="chart" role="img" :aria-label="t('dash.throughput')"></div>
    <div v-if="tip.show" class="chart-tip" :style="tip.flip ? { right: `calc(100% - ${tip.x - 12}px)` } : { left: tip.x + 12 + 'px' }"
      :dir="i18n.lang === 'fa' ? 'rtl' : 'ltr'">
      <div class="t num">{{ tip.time }}</div>
      <div class="pair tab">
        <span><i class="key up"></i>{{ t('common.upload') }} <b class="num">{{ rate(tip.up) }}</b></span>
        <span><i class="key down"></i>{{ t('common.download') }} <b class="num">{{ rate(tip.down) }}</b></span>
      </div>
    </div>
  </div>
</template>
