<script setup>
// One forward drawn as a patched route: listen port ── protocol ──▶ destination.
import { computed } from 'vue'
import { t } from '../i18n.js'

const props = defineProps({
  port: [Number, String],
  protocol: String,
  ip: String,
  targetPort: [Number, String],
  enabled: { type: Boolean, default: true },
  flowing: Boolean,
})
const proto = computed(() => (props.protocol === 'both' ? 'TCP+UDP' : (props.protocol || '').toUpperCase()))
const label = computed(() =>
  t('fw.routeLabel', { port: props.port || '?', proto: proto.value, dest: `${props.ip || '?'}:${props.targetPort || '?'}` }))
</script>

<template>
  <div class="route" :class="{ off: !enabled, flowing: enabled && flowing }" :aria-label="label" role="img">
    <span class="port num">{{ port || '—' }}</span>
    <span class="wire" aria-hidden="true"><span class="proto">{{ proto }}</span></span>
    <span class="dest num">{{ ip || '—' }}<span class="muted">:</span>{{ targetPort || '—' }}</span>
  </div>
</template>
