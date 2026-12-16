import { reactive } from 'vue'
import { errText } from './i18n.js'

// Toasts
export const toasts = reactive([])
let seq = 0
export function toast(msg, kind = 'info') {
  const id = ++seq
  toasts.push({ id, msg, kind })
  setTimeout(() => {
    const i = toasts.findIndex((x) => x.id === id)
    if (i >= 0) toasts.splice(i, 1)
  }, kind === 'error' ? 6000 : 2600)
}
export const toastErr = (e) => toast(errText(e), 'error')

// Promise-based confirm dialog. `action` names the button after what it does.
export const dialog = reactive({ open: false, text: '', danger: false, action: '', resolve: null })
export function confirmBox(text, { danger = false, action = '' } = {}) {
  return new Promise((resolve) => Object.assign(dialog, { open: true, text, danger, action, resolve }))
}
export function closeDialog(v) {
  dialog.open = false
  dialog.resolve?.(v)
}
