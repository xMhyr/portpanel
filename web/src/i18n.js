import { reactive } from 'vue'

const messages = {
  en: {
    app: 'PortPanel',
    nav: { dashboard: 'Dashboard', forwards: 'Forwards', backup: 'Backup', settings: 'Settings' },
    login: { title: 'Sign in', user: 'Username', pass: 'Password', submit: 'Sign in' },
    logout: 'Log out',
    common: {
      save: 'Save', cancel: 'Cancel', delete: 'Delete', edit: 'Edit', add: 'Add', reset: 'Reset',
      yes: 'Yes', no: 'No', confirm: 'Confirm', close: 'Close', search: 'Search…', loading: 'Loading…',
      enabled: 'Enabled', disabled: 'Disabled', since: 'since', never: 'never', total: 'Total',
      upload: 'Upload', download: 'Download', live: 'Live',
    },
    dash: {
      cpu: 'CPU', ram: 'RAM', swap: 'Swap', disk: 'Disk', load: 'Load', uptime: 'Uptime',
      conns: 'Connections', network: 'Server network', netLive: 'Network speed (all traffic)',
      serverTotal: 'Server traffic', fwTotal: 'Forwarded traffic', fwCount: 'Forwards',
      active: 'active', resetServer: 'Reset server traffic', resetForwards: 'Reset all forwards traffic',
      host: 'Host', engine: 'Engine',
    },
    fw: {
      title: 'Port forwards', add: 'New forward', edit: 'Edit forward', name: 'Name', protocol: 'Protocol',
      listen: 'Listen port', target: 'Destination', targetIp: 'Destination IP', targetPort: 'Destination port',
      note: 'Note', speed: 'Speed', usage: 'Usage', status: 'Status', actions: 'Actions', both: 'TCP+UDP',
      empty: 'No forwards yet. Add the first one.', confirmDelete: 'Delete forward "{name}"? Its connections are closed immediately.',
      confirmReset: 'Reset traffic of "{name}"?', forceQ: '{msg}\n\nForward anyway? The program on this port will stop receiving traffic.',
      resetTraffic: 'Reset traffic',
    },
    backup: {
      title: 'Backup', download: 'Download backup', downloadHint: 'All forwards and their traffic totals as a JSON file.',
      restore: 'Restore backup', choose: 'Choose file', mode: 'Mode', merge: 'Merge (add forwards with free ports)',
      replace: 'Replace (delete current forwards first)', keepTraffic: 'Restore traffic totals',
      preview: 'Check file', apply: 'Restore now', result: 'Result', added: 'to add', skipped: 'skipped',
      replaced: 'current forwards removed', problems: 'Problems', done: 'Backup restored', autosave: 'Previous state saved to',
      confirmReplace: 'All current forwards will be replaced. Continue?',
    },
    set: {
      display: 'Display', language: 'Language', theme: 'Theme', dark: 'Dark', light: 'Light',
      rateUnit: 'Speed unit', totalUnit: 'Traffic unit', auto: 'Auto', autoBytes: 'Auto (bytes/s)', autoBits: 'Auto (bits/s)',
      panel: 'Panel access', port: 'Port', path: 'Secret path', listen: 'Listen IP (empty = all)',
      cert: 'TLS certificate file (optional)', key: 'TLS key file (optional)', https: 'HTTPS is optional: leave both empty to use HTTP.',
      restartWarn: 'The panel restarts and opens at the new address.', account: 'Admin account', username: 'Username',
      currentPass: 'Current password', newPass: 'New password (empty = keep)', saved: 'Saved',
      moving: 'Restarting… redirecting to the new address',
    },
    err: {
      network: 'Cannot reach the panel', bad_credentials: 'Wrong username or password',
      locked: 'Too many attempts. Try again in 15 minutes.', port_taken: 'This port is already forwarded',
      port_in_use: 'This port is used by a program on the server', panel_port: 'This port is used by the panel',
      bad_target_ip: 'Enter a valid IPv4 address', bad_listen_port: 'Listen port must be 1-65535',
      bad_target_port: 'Destination port must be 1-65535', bad_password: 'Current password is wrong',
      weak_password: 'Password must be at least 8 characters', bad_backup: 'This is not a valid PortPanel backup',
      engine: 'Forwarding engine problem',
    },
  },
  fa: {
    app: 'پورت‌پنل',
    nav: { dashboard: 'داشبورد', forwards: 'فورواردها', backup: 'بکاپ', settings: 'تنظیمات' },
    login: { title: 'ورود به پنل', user: 'نام کاربری', pass: 'رمز عبور', submit: 'ورود' },
    logout: 'خروج',
    common: {
      save: 'ذخیره', cancel: 'انصراف', delete: 'حذف', edit: 'ویرایش', add: 'افزودن', reset: 'ریست',
      yes: 'بله', no: 'خیر', confirm: 'تأیید', close: 'بستن', search: 'جستجو…', loading: 'در حال بارگذاری…',
      enabled: 'فعال', disabled: 'غیرفعال', since: 'از', never: 'هرگز', total: 'مجموع',
      upload: 'آپلود', download: 'دانلود', live: 'زنده',
    },
    dash: {
      cpu: 'پردازنده', ram: 'رم', swap: 'سواپ', disk: 'دیسک', load: 'بار سیستم', uptime: 'زمان روشن بودن',
      conns: 'اتصال‌ها', network: 'شبکهٔ سرور', netLive: 'سرعت شبکه (کل ترافیک)',
      serverTotal: 'ترافیک سرور', fwTotal: 'ترافیک فورواردها', fwCount: 'فورواردها',
      active: 'فعال', resetServer: 'ریست ترافیک سرور', resetForwards: 'ریست ترافیک همهٔ فورواردها',
      host: 'سرور', engine: 'موتور',
    },
    fw: {
      title: 'پورت فورواردها', add: 'فوروارد جدید', edit: 'ویرایش فوروارد', name: 'نام', protocol: 'پروتکل',
      listen: 'پورت ورودی', target: 'مقصد', targetIp: 'IP مقصد', targetPort: 'پورت مقصد',
      note: 'یادداشت', speed: 'سرعت', usage: 'مصرف', status: 'وضعیت', actions: 'عملیات', both: 'TCP+UDP',
      empty: 'هنوز فورواردی نساخته‌اید. اولین را اضافه کنید.', confirmDelete: 'فوروارد «{name}» حذف شود؟ اتصال‌های آن فوراً قطع می‌شوند.',
      confirmReset: 'ترافیک «{name}» ریست شود؟', forceQ: '{msg}\n\nبا این حال فوروارد شود؟ برنامه‌ای که روی این پورت است دیگر ترافیک دریافت نمی‌کند.',
      resetTraffic: 'ریست ترافیک',
    },
    backup: {
      title: 'بکاپ', download: 'دانلود بکاپ', downloadHint: 'همهٔ فورواردها و مصرفشان در یک فایل JSON.',
      restore: 'بازگردانی بکاپ', choose: 'انتخاب فایل', mode: 'حالت', merge: 'ادغام (فورواردهایی که پورتشان آزاد است اضافه شوند)',
      replace: 'جایگزینی (فورواردهای فعلی اول حذف شوند)', keepTraffic: 'بازگردانی مصرف ترافیک',
      preview: 'بررسی فایل', apply: 'بازگردانی', result: 'نتیجه', added: 'اضافه می‌شود', skipped: 'رد شد',
      replaced: 'فوروارد فعلی حذف می‌شود', problems: 'مشکلات', done: 'بکاپ بازگردانی شد', autosave: 'وضعیت قبلی ذخیره شد در',
      confirmReplace: 'همهٔ فورواردهای فعلی جایگزین می‌شوند. ادامه می‌دهید؟',
    },
    set: {
      display: 'نمایش', language: 'زبان', theme: 'پوسته', dark: 'تیره', light: 'روشن',
      rateUnit: 'واحد سرعت', totalUnit: 'واحد ترافیک', auto: 'خودکار', autoBytes: 'خودکار (بایت/ثانیه)', autoBits: 'خودکار (بیت/ثانیه)',
      panel: 'دسترسی پنل', port: 'پورت', path: 'مسیر مخفی', listen: 'IP شنود (خالی = همه)',
      cert: 'فایل گواهی TLS (اختیاری)', key: 'فایل کلید TLS (اختیاری)', https: 'HTTPS اختیاری است؛ برای HTTP هر دو را خالی بگذارید.',
      restartWarn: 'پنل ری‌استارت می‌شود و در آدرس جدید باز می‌شود.', account: 'حساب مدیر', username: 'نام کاربری',
      currentPass: 'رمز فعلی', newPass: 'رمز جدید (خالی = بدون تغییر)', saved: 'ذخیره شد',
      moving: 'در حال ری‌استارت… انتقال به آدرس جدید',
    },
    err: {
      network: 'ارتباط با پنل برقرار نشد', bad_credentials: 'نام کاربری یا رمز اشتباه است',
      locked: 'تلاش‌های زیاد. ۱۵ دقیقه دیگر دوباره امتحان کنید.', port_taken: 'این پورت قبلاً فوروارد شده است',
      port_in_use: 'این پورت توسط برنامه‌ای روی سرور استفاده می‌شود', panel_port: 'این پورت مال خود پنل است',
      bad_target_ip: 'یک آدرس IPv4 معتبر وارد کنید', bad_listen_port: 'پورت ورودی باید بین ۱ تا ۶۵۵۳۵ باشد',
      bad_target_port: 'پورت مقصد باید بین ۱ تا ۶۵۵۳۵ باشد', bad_password: 'رمز فعلی اشتباه است',
      weak_password: 'رمز باید حداقل ۸ کاراکتر باشد', bad_backup: 'این فایل بکاپ معتبر پورت‌پنل نیست',
      engine: 'مشکل در موتور فوروارد',
    },
  },
}

export const i18n = reactive({ lang: localStorage.getItem('pp_lang') || (navigator.language?.startsWith('fa') ? 'fa' : 'en') })

export function setLang(l) {
  i18n.lang = l
  localStorage.setItem('pp_lang', l)
  document.documentElement.lang = l
  document.documentElement.dir = l === 'fa' ? 'rtl' : 'ltr'
  document.title = messages[l].app
}
setLang(i18n.lang)

export function t(key, params) {
  const get = (l) => key.split('.').reduce((o, k) => (o == null ? o : o[k]), messages[l])
  let s = get(i18n.lang) ?? get('en') ?? key
  if (params) for (const [k, v] of Object.entries(params)) s = s.replaceAll(`{${k}}`, v)
  return s
}

/** Translated message for an API error, falling back to the server text. */
export function errText(e) {
  if (!e) return ''
  if (e.code && t(`err.${e.code}`) !== `err.${e.code}`) return t(`err.${e.code}`)
  return e.message || String(e)
}
