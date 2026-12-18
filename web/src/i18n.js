import { reactive } from 'vue'

const messages = {
  en: {
    app: 'PortPanel',
    nav: { dashboard: 'Overview', forwards: 'Forwards', backup: 'Backup', settings: 'Settings' },
    login: {
      intro: 'Sign in to manage the forwards on this server.',
      user: 'Username', pass: 'Password', submit: 'Sign in',
    },
    bar: { live: 'Live', offline: 'Reconnecting', theme: 'Change theme (now: {name})', lang: 'فارسی', logout: 'Sign out' },
    common: {
      save: 'Save', cancel: 'Cancel', delete: 'Delete', edit: 'Edit', reset: 'Reset', close: 'Close',
      search: 'Search forwards', loading: 'Loading…', upload: 'Upload', download: 'Download', total: 'Total',
      since: 'since {date}', confirm: 'Confirm',
    },
    dash: {
      throughput: 'Network traffic', window: 'last 90 seconds, whole server',
      host: 'Server', cpu: 'CPU', ram: 'Memory', disk: 'Disk', swap: 'Swap', load: 'Load', uptime: 'Running for', conns: 'Open connections',
      cores: '{n} cores',
      connsShort: 'Connections', connsHint: 'Connections the kernel is tracking (almost all of them forwarded) out of its limit. New connections are dropped when it is full.',
      cpuAvg: 'CPU, last minute', cpuChart: 'CPU use over the last 90 seconds',
      ledger: 'Traffic used', server: 'Whole server', forwards: 'All forwards',
      resetServerQ: 'Reset the whole-server traffic counter to zero?', resetForwardsQ: 'Reset the traffic of every forward to zero?',
      resetDone: 'Traffic reset',
      busiest: 'Busiest forwards', busyEmpty: 'No traffic is passing through forwards right now.',
      seeAll: 'All forwards',
      system: 'System', version: 'PortPanel version',
    },
    fw: {
      title: 'Forwards', add: 'New forward', edit: 'Edit forward', name: 'Name', namePh: 'e.g. Germany server', kind: 'Type', kindPh: 'e.g. Reality Vision', allKinds: 'All types',
      protocol: 'Protocol', listen: 'Port on this server', targetIp: 'Destination IP', targetPort: 'Destination port',
      note: 'Note', enable: 'Start forwarding when saved',
      colRoute: 'Route', colName: 'Name', colLive: 'Speed now', colUsage: 'Used',
      emptyTitle: 'No forwards yet', emptyText: "Forward a port on this server to another server's IP and port.",
      noMatch: 'No forward matches “{q}”.',
      confirmDelete: 'Delete the forward on port {port}? Open connections on it are closed immediately.',
      confirmReset: 'Reset the traffic of the forward on port {port} to zero?',
      forceQ: '{msg}\n\nForward it anyway? That program will stop receiving traffic on this port.',
      routeLabel: 'Port {port} forwards {proto} to {dest}',
      sort: 'Sort by', sortPort: 'Port', sortName: 'Name', sortSpeed: 'Speed now', sortUsage: 'Traffic used',
      added: 'Forward added', saved: 'Forward saved', deleted: 'Forward deleted', on: 'Forward turned on', off: 'Forward turned off',
      toggle: 'Forward on port {port}', resetTraffic: 'Reset traffic',
    },
    backup: {
      download: 'Download a backup', downloadHint: 'Saves every forward and its traffic totals in one JSON file.',
      downloadBtn: 'Download backup',
      restore: 'Restore a backup', file: 'Backup file', mode: 'How to restore',
      merge: 'Add to current', mergeHint: 'Forwards whose port is free are added; the rest are skipped.',
      replace: 'Replace all', replaceHint: 'Current forwards are deleted first.',
      keepTraffic: 'Restore traffic totals too',
      check: 'Check file', apply: 'Restore backup',
      willAdd: '{n} forwards will be added', willSkip: '{n} skipped', willRemove: '{n} current forwards will be removed',
      added: '{n} forwards added', problems: 'Skipped forwards',
      done: 'Backup restored', autosave: 'Your previous forwards were saved to:',
      confirmReplace: 'Delete all current forwards and restore the backup?',
    },
    set: {
      conns: 'Connections', connsNow: 'in use',
      connsIntro: 'The kernel tracks every forwarded connection. When the table is full, new connections are refused. Changes apply right away; nobody is disconnected.',
      connMax: 'Connection limit', autoVal: 'Automatic ({v})',
      connMem: 'When full, {n} connections take about {mb} MB ({pct}% of RAM).',
      connIdle: 'Forget idle connections after', autoIdle: 'Automatic (6 hours)',
      connIdleHint: 'A connection that passes no data for this long is dropped from the table. Active users are never affected.',
      connsNowDetail: 'Now: idle connections kept for {idle}, hash table {b} buckets.',
      saveConns: 'Save connection settings', restartConns: 'Restart forwarding',
      restartHint: 'Cuts every forwarded connection and empties the table; forwarding keeps running and users reconnect within seconds.',
      restartConfirm: 'Cut all forwarded connections now? Every user is disconnected for a moment and their apps reconnect on their own.',
      restarted: '{n} connections cut. Users are reconnecting.', minutes: '{n} minutes', hours: '{n} hours',
      display: 'Display', language: 'Language', theme: 'Theme', dark: 'Dark', black: 'Deep dark', light: 'Light',
      rateUnit: 'Speed unit', totalUnit: 'Traffic unit', auto: 'Automatic', autoBytes: 'Automatic (bytes)', autoBits: 'Automatic (bits)',
      displayHint: 'Saved in this browser only.',
      panel: 'Panel address', port: 'Port', path: 'Secret path', listen: 'Listen on IP', listenPh: 'All addresses',
      cert: 'Certificate file', key: 'Private key file',
      https: 'HTTPS is optional. Leave both files empty to use HTTP.',
      restartWarn: 'The panel restarts and opens at the new address. Continue?', savePanel: 'Save and restart',
      account: 'Admin account', username: 'Username', currentPass: 'Current password', newPass: 'New password',
      newPassHint: 'Leave empty to keep the current password.', saveAccount: 'Save account',
      saved: 'Settings saved', moving: 'Restarting. Opening the new address…',
    },
    alerts: {
      conntrack_full: { title: 'Connection table is {v}% full', hint: 'When it fills up, new user connections are dropped. Move some forwards to another server or add RAM.' },
      conntrack_drop: { title: 'New connections were dropped', hint: 'In the last 5 minutes the connection table was full and the kernel refused new connections. Users saw failed connects.' },
      packet_drop: { title: 'Packets were dropped', hint: 'In the last 5 minutes the CPU could not keep up with incoming packets. Users may see slow speeds or disconnects. A server with more CPU cores helps.' },
      cpu_high: { title: 'CPU has averaged {v}% over the last minute', hint: 'Forwarding slows down when the CPU is full. Consider a server with more cores, or spread forwards over several servers.' },
      mem_high: { title: 'Memory is {v}% used', hint: 'Free memory is running out; check which programs use it.' },
      disk_full: { title: 'Disk is {v}% full', hint: 'Free some space. The panel stores its data and backups on this disk.' },
    },
    err: {
      network: 'The panel cannot be reached. Check your connection.',
      bad_credentials: 'Wrong username or password.',
      locked: 'Too many failed attempts. Try again in 15 minutes.',
      port_taken: 'Another forward already uses this port.',
      port_in_use: 'A program on this server already listens on this port.',
      panel_port: 'The panel itself uses this port.',
      bad_target_ip: 'Enter a valid IPv4 address, like 203.0.113.10.',
      bad_listen_port: 'The port must be between 1 and 65535.',
      bad_target_port: 'The destination port must be between 1 and 65535.',
      bad_password: 'The current password is wrong.',
      weak_password: 'Use at least 8 characters.',
      bad_backup: 'This file is not a PortPanel backup.',
      engine: 'Forwarding is not working',
    },
  },
  fa: {
    app: 'پورت‌پنل',
    nav: { dashboard: 'نمای کلی', forwards: 'فورواردها', backup: 'بکاپ', settings: 'تنظیمات' },
    login: {
      intro: 'برای مدیریت فورواردهای این سرور وارد شوید.',
      user: 'نام کاربری', pass: 'رمز عبور', submit: 'ورود',
    },
    bar: { live: 'زنده', offline: 'در حال اتصال', theme: 'تغییر پوسته (الان: {name})', lang: 'English', logout: 'خروج' },
    common: {
      save: 'ذخیره', cancel: 'انصراف', delete: 'حذف', edit: 'ویرایش', reset: 'صفر کردن', close: 'بستن',
      search: 'جستجو در فورواردها', loading: 'در حال بارگذاری…', upload: 'آپلود', download: 'دانلود', total: 'مجموع',
      since: 'از {date}', confirm: 'تأیید',
    },
    dash: {
      throughput: 'ترافیک شبکه', window: '۹۰ ثانیهٔ اخیر، کل سرور',
      host: 'سرور', cpu: 'پردازنده', ram: 'حافظه', disk: 'دیسک', swap: 'سواپ', load: 'بار سیستم', uptime: 'روشن از', conns: 'اتصال‌های باز',
      cores: '{n} هسته',
      connsShort: 'اتصال‌ها', connsHint: 'اتصال‌هایی که کرنل دنبال می‌کند (تقریباً همه فوروارد شده‌اند) از سقف مجاز. وقتی پر شود، اتصال‌های جدید رد می‌شوند.',
      cpuAvg: 'CPU دقیقهٔ اخیر', cpuChart: 'مصرف CPU در ۹۰ ثانیهٔ اخیر',
      ledger: 'ترافیک مصرف‌شده', server: 'کل سرور', forwards: 'همهٔ فورواردها',
      resetServerQ: 'شمارندهٔ ترافیک کل سرور صفر شود؟', resetForwardsQ: 'ترافیک همهٔ فورواردها صفر شود؟',
      resetDone: 'ترافیک صفر شد',
      busiest: 'پرترافیک‌ترین فورواردها', busyEmpty: 'الان ترافیکی از فورواردها عبور نمی‌کند.',
      seeAll: 'همهٔ فورواردها',
      system: 'سیستم', version: 'نسخهٔ پورت‌پنل',
    },
    fw: {
      title: 'فورواردها', add: 'فوروارد جدید', edit: 'ویرایش فوروارد', name: 'نام', namePh: 'مثلاً سرور آلمان', kind: 'نوع', kindPh: 'مثلاً Reality Vision', allKinds: 'همهٔ انواع',
      protocol: 'پروتکل', listen: 'پورت روی این سرور', targetIp: 'IP مقصد', targetPort: 'پورت مقصد',
      note: 'یادداشت', enable: 'بعد از ذخیره فوروارد شروع شود',
      colRoute: 'مسیر', colName: 'نام', colLive: 'سرعت فعلی', colUsage: 'مصرف',
      emptyTitle: 'هنوز فورواردی ندارید', emptyText: 'یک پورت این سرور را به IP و پورت سرور دیگری فوروارد کنید.',
      noMatch: 'فورواردی با «{q}» پیدا نشد.',
      confirmDelete: 'فوروارد پورت {port} حذف شود؟ اتصال‌های باز آن همان لحظه قطع می‌شوند.',
      confirmReset: 'ترافیک فوروارد پورت {port} صفر شود؟',
      forceQ: '{msg}\n\nبا این حال فوروارد شود؟ آن برنامه دیگر روی این پورت ترافیکی دریافت نمی‌کند.',
      routeLabel: 'پورت {port} ترافیک {proto} را به {dest} می‌فرستد',
      sort: 'مرتب‌سازی', sortPort: 'پورت', sortName: 'نام', sortSpeed: 'سرعت فعلی', sortUsage: 'مصرف',
      added: 'فوروارد اضافه شد', saved: 'فوروارد ذخیره شد', deleted: 'فوروارد حذف شد', on: 'فوروارد روشن شد', off: 'فوروارد خاموش شد',
      toggle: 'فوروارد پورت {port}', resetTraffic: 'صفر کردن ترافیک',
    },
    backup: {
      download: 'دانلود بکاپ', downloadHint: 'همهٔ فورواردها و مصرفشان در یک فایل JSON ذخیره می‌شود.',
      downloadBtn: 'دانلود بکاپ',
      restore: 'بازگردانی بکاپ', file: 'فایل بکاپ', mode: 'نحوهٔ بازگردانی',
      merge: 'افزودن به فعلی', mergeHint: 'فورواردهایی که پورتشان آزاد است اضافه می‌شوند و بقیه رد می‌شوند.',
      replace: 'جایگزینی کامل', replaceHint: 'اول همهٔ فورواردهای فعلی حذف می‌شوند.',
      keepTraffic: 'مصرف ترافیک هم بازگردانی شود',
      check: 'بررسی فایل', apply: 'بازگردانی بکاپ',
      willAdd: '{n} فوروارد اضافه می‌شود', willSkip: '{n} مورد رد می‌شود', willRemove: '{n} فوروارد فعلی حذف می‌شود',
      added: '{n} فوروارد اضافه شد', problems: 'موارد ردشده',
      done: 'بکاپ بازگردانی شد', autosave: 'فورواردهای قبلی در این فایل ذخیره شدند:',
      confirmReplace: 'همهٔ فورواردهای فعلی حذف و بکاپ بازگردانی شود؟',
    },
    set: {
      conns: 'اتصال‌ها', connsNow: 'در حال استفاده',
      connsIntro: 'کرنل هر اتصال فورواردشده را در یک جدول نگه می‌دارد. وقتی جدول پر شود، اتصال‌های جدید رد می‌شوند. تغییرات فوراً اعمال می‌شود و کسی قطع نمی‌شود.',
      connMax: 'سقف تعداد اتصال‌ها', autoVal: 'خودکار ({v})',
      connMem: 'در حالت پر، {n} اتصال حدود {mb} مگابایت رم می‌گیرد ({pct}٪ رم).',
      connIdle: 'حذف اتصال بی‌ترافیک بعد از', autoIdle: 'خودکار (6 ساعت)',
      connIdleHint: 'اتصالی که این مدت هیچ داده‌ای رد نکند از جدول حذف می‌شود. کاربران فعال تحت تأثیر قرار نمی‌گیرند.',
      connsNowDetail: 'الان: اتصال بی‌ترافیک {idle} نگه داشته می‌شود، جدول هش {b} خانه.',
      saveConns: 'ذخیرهٔ تنظیمات اتصال', restartConns: 'ری‌استارت فورواردها',
      restartHint: 'همهٔ اتصال‌های فورواردشده قطع و جدول خالی می‌شود؛ فوروارد کار می‌کند و کاربران در چند ثانیه دوباره وصل می‌شوند.',
      restartConfirm: 'همهٔ اتصال‌های فورواردشده الان قطع شوند؟ همهٔ کاربران یک لحظه قطع می‌شوند و برنامه‌هایشان خودشان دوباره وصل می‌شوند.',
      restarted: '{n} اتصال قطع شد. کاربران در حال اتصال دوباره هستند.', minutes: '{n} دقیقه', hours: '{n} ساعت',
      display: 'نمایش', language: 'زبان', theme: 'پوسته', dark: 'تیره', black: 'مشکی', light: 'روشن',
      rateUnit: 'واحد سرعت', totalUnit: 'واحد ترافیک', auto: 'خودکار', autoBytes: 'خودکار (بایت)', autoBits: 'خودکار (بیت)',
      displayHint: 'فقط در همین مرورگر ذخیره می‌شود.',
      panel: 'آدرس پنل', port: 'پورت', path: 'مسیر مخفی', listen: 'IP شنود', listenPh: 'همهٔ آدرس‌ها',
      cert: 'فایل گواهی', key: 'فایل کلید خصوصی',
      https: 'HTTPS اختیاری است. برای استفاده از HTTP هر دو فایل را خالی بگذارید.',
      restartWarn: 'پنل ری‌استارت می‌شود و در آدرس جدید باز می‌شود. ادامه می‌دهید؟', savePanel: 'ذخیره و ری‌استارت',
      account: 'حساب مدیر', username: 'نام کاربری', currentPass: 'رمز فعلی', newPass: 'رمز جدید',
      newPassHint: 'برای نگه داشتن رمز فعلی خالی بگذارید.', saveAccount: 'ذخیرهٔ حساب',
      saved: 'تنظیمات ذخیره شد', moving: 'در حال ری‌استارت. آدرس جدید باز می‌شود…',
    },
    alerts: {
      conntrack_full: { title: 'جدول اتصال‌ها {v}٪ پر است', hint: 'وقتی پر شود، اتصال‌های جدید کاربرها رد می‌شوند. بعضی فورواردها را به سرور دیگری ببرید یا رم سرور را بیشتر کنید.' },
      conntrack_drop: { title: 'اتصال‌های جدید رد شدند', hint: 'در ۵ دقیقهٔ اخیر جدول اتصال‌ها پر بود و کرنل اتصال‌های جدید را نپذیرفت. کاربرها با خطای اتصال روبه‌رو شدند.' },
      packet_drop: { title: 'بسته‌ها از دست رفتند', hint: 'در ۵ دقیقهٔ اخیر CPU به پردازش بسته‌های ورودی نرسید. کاربرها ممکن است کندی یا قطعی ببینند. سرور با هستهٔ بیشتر کمک می‌کند.' },
      cpu_high: { title: 'میانگین CPU در دقیقهٔ اخیر {v}٪ بوده', hint: 'وقتی CPU پر است فوروارد کند می‌شود. سرور با هستهٔ بیشتر بگیرید یا فورواردها را بین چند سرور پخش کنید.' },
      mem_high: { title: '{v}٪ رم استفاده شده', hint: 'رم آزاد رو به اتمام است؛ ببینید کدام برنامه‌ها آن را مصرف می‌کنند.' },
      disk_full: { title: 'دیسک {v}٪ پر است', hint: 'کمی فضا آزاد کنید. پنل داده‌ها و بکاپ‌هایش را روی همین دیسک نگه می‌دارد.' },
    },
    err: {
      network: 'ارتباط با پنل برقرار نشد. اتصال اینترنت را بررسی کنید.',
      bad_credentials: 'نام کاربری یا رمز اشتباه است.',
      locked: 'تلاش ناموفق زیاد بود. ۱۵ دقیقهٔ دیگر دوباره امتحان کنید.',
      port_taken: 'فوروارد دیگری از این پورت استفاده می‌کند.',
      port_in_use: 'برنامه‌ای روی این سرور از این پورت استفاده می‌کند.',
      panel_port: 'خود پنل از این پورت استفاده می‌کند.',
      bad_target_ip: 'یک آدرس IPv4 معتبر وارد کنید، مثل 203.0.113.10',
      bad_listen_port: 'پورت باید بین ۱ تا ۶۵۵۳۵ باشد.',
      bad_target_port: 'پورت مقصد باید بین ۱ تا ۶۵۵۳۵ باشد.',
      bad_password: 'رمز فعلی اشتباه است.',
      weak_password: 'رمز باید حداقل ۸ کاراکتر باشد.',
      bad_backup: 'این فایل بکاپ پورت‌پنل نیست.',
      engine: 'فوروارد کار نمی‌کند',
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
