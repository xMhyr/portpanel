<script setup>
import { t } from '../i18n.js'
</script>

<template>
  <div class="wordmark">
    <svg width="26" height="16" viewBox="0 0 26 16" fill="none" aria-hidden="true" class="mark">
      <circle cx="4" cy="8" r="3" fill="currentColor" />
      <path d="M7 8h11" stroke="currentColor" stroke-width="1.6" />
      <path d="M16 4.5 19.5 8 16 11.5" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" />
      <circle cx="22.5" cy="8" r="2.5" stroke="currentColor" stroke-width="1.6" />
    </svg>
    <span>{{ t('app') }}</span>
  </div>
</template>

<style scoped>
[dir='rtl'] .mark { transform: scaleX(-1); }
</style>
