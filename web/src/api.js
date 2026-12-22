// The server's JSON API, and the two things a browser and the Android shell
// do differently: saving a file and opening the guide.

export class ApiError extends Error {
  constructor(status, message) {
    super(message)
    this.status = status
  }
}

let onUnauthorized = () => {}
// setUnauthorizedHandler is called once by the app, which shows the login
// screen when any request comes back 401.
export function setUnauthorizedHandler(fn) { onUnauthorized = fn }

async function request(method, path, body, contentType) {
  const init = { method, headers: {}, credentials: 'same-origin' }
  if (body !== undefined) {
    init.headers['Content-Type'] = contentType || 'application/json'
    init.body = contentType ? body : JSON.stringify(body)
  }
  let res
  try {
    res = await fetch(path, init)
  } catch {
    throw new ApiError(0, 'The server cannot be reached.')
  }
  if (res.status === 401 && path !== '/api/login') onUnauthorized()
  return res
}

async function json(method, path, body, contentType) {
  const res = await request(method, path, body, contentType)
  let data = null
  try { data = await res.json() } catch { /* an empty or non-JSON body */ }
  if (!res.ok) throw new ApiError(res.status, (data && data.error) || `The server answered ${res.status}.`)
  return data
}

export const api = {
  get: (path) => json('GET', path),
  post: (path, body) => json('POST', path, body ?? {}),
  put: (path, body) => json('PUT', path, body),
  del: (path) => json('DELETE', path),
  // upload sends a file's text as the request body (CSV imports, restore).
  upload: (path, text, type = 'text/csv') => json('POST', path, text, type),
}

// bridge is the Android shell's interface, absent in a browser.
export const bridge = () => (typeof window !== 'undefined' && window.HHFAndroid) || null

function toBase64(buffer) {
  const bytes = new Uint8Array(buffer)
  let s = ''
  for (let i = 0; i < bytes.length; i += 0x8000) s += String.fromCharCode(...bytes.subarray(i, i + 0x8000))
  return btoa(s)
}

function nameFrom(res, fallback) {
  const m = /filename="?([^";]+)"?/.exec(res.headers.get('Content-Disposition') || '')
  return m ? m[1] : fallback
}

// download fetches a file from the API and saves it: through the Android
// shell where there is one (a WebView cannot save a download itself),
// otherwise the browser's own way.
export async function download(path, fallbackName, name) {
  const res = await request('GET', path)
  if (!res.ok) throw new ApiError(res.status, `The download failed (${res.status}).`)
  // A name from the caller wins over the server's: the server on a phone
  // only knows the date in UTC.
  name = name || nameFrom(res, fallbackName)
  const type = (res.headers.get('Content-Type') || 'application/octet-stream').split(';')[0]
  const buf = await res.arrayBuffer()
  const b = bridge()
  if (b && b.saveFile) {
    b.saveFile(name, type, toBase64(buf))
    return name
  }
  const url = URL.createObjectURL(new Blob([buf], { type }))
  const a = document.createElement('a')
  a.href = url
  a.download = name
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 10000)
  return name
}

// openGuide shows the investor guide: a new tab in a browser, the phone's
// PDF viewer in the Android shell.
export async function openGuide() {
  const b = bridge()
  if (!(b && b.openFile)) {
    window.open('/guide.pdf', '_blank', 'noopener')
    return
  }
  const res = await request('GET', '/guide.pdf')
  if (!res.ok) throw new ApiError(res.status, 'The guide could not be opened.')
  b.openFile('HHF2026-QQQM70-VTI30-Investor-Guide.pdf', 'application/pdf', toBase64(await res.arrayBuffer()))
}

// openReview shows the fund review the same way.
export async function openReview() {
  const b = bridge()
  if (!(b && b.openFile)) {
    window.open('/fund-review.pdf', '_blank', 'noopener')
    return
  }
  const res = await request('GET', '/fund-review.pdf')
  if (!res.ok) throw new ApiError(res.status, 'The fund review could not be opened.')
  b.openFile('HHF2026-2027-Fund-Review.pdf', 'application/pdf', toBase64(await res.arrayBuffer()))
}

// readFile returns the text of a file chosen in an <input type="file">.
export function readFile(file) {
  return new Promise((resolve, reject) => {
    const r = new FileReader()
    r.onload = () => resolve(String(r.result))
    r.onerror = () => reject(new Error('The file could not be read.'))
    r.readAsText(file)
  })
}
