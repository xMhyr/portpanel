// API base = the panel's secret path, e.g. "/abc123/".
export const base = location.pathname.replace(/[^/]*$/, '')

export class ApiError extends Error {
  constructor(status, code, message, data) {
    super(message)
    this.status = status
    this.code = code
    this.data = data
  }
}

let onUnauthorized = () => {}
export function setUnauthorizedHandler(fn) { onUnauthorized = fn }

export async function api(method, path, body, { raw = false } = {}) {
  const opts = { method, headers: { 'X-Requested-With': 'portpanel' }, credentials: 'same-origin' }
  if (body !== undefined) {
    if (raw) opts.body = body
    else {
      opts.headers['Content-Type'] = 'application/json'
      opts.body = JSON.stringify(body)
    }
  }
  let res
  try {
    res = await fetch(base + 'api/' + path, opts)
  } catch {
    throw new ApiError(0, 'network', 'network error')
  }
  let data = null
  const ct = res.headers.get('content-type') || ''
  if (ct.includes('application/json')) data = await res.json().catch(() => null)
  if (!res.ok) {
    if (res.status === 401 && path !== 'login') onUnauthorized()
    throw new ApiError(res.status, data?.error || 'http_' + res.status, data?.message || res.statusText, data)
  }
  return data
}

export const get = (p) => api('GET', p)
export const post = (p, b) => api('POST', p, b ?? {})
export const put = (p, b) => api('PUT', p, b)
export const del = (p) => api('DELETE', p)
