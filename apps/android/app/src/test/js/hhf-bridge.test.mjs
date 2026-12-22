// The page's side of the bridge, run as the web view runs it: the script
// from assets, evaluated in a page that has (or has not) been given the
// message port, with the app's end of the port played here.
//
//   node --test apps/android/app/src/test/js/hhf-bridge.test.mjs
//
// What the app does with each message is tested on the JVM (core/BridgeTest).

import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import vm from 'node:vm'

const source = readFileSync(
  fileURLToPath(new URL('../../main/assets/hhf-bridge.js', import.meta.url)),
  'utf8',
)

// As PageBridge.script() does: the version is written in as a JSON string.
const script = (version = '0.1.0') => source.replace('"__HHF_APP_VERSION__"', JSON.stringify(version))

// A page: a window that is its own global object, as in a browser.
function page({ withPort = true, version } = {}) {
  const sent = []
  const window = {}
  window.window = window
  if (withPort) window.HHFAndroidPort = { postMessage: (m) => sent.push(m) }
  const context = vm.createContext(window)
  const run = () => vm.runInContext(script(version), context)
  run()
  // The page's own script, in the page: strict, so a refused write throws.
  const evaluate = (code) => vm.runInContext(`'use strict'; ${code}`, context)
  return { window, sent, run, evaluate, messages: () => sent.map((m) => JSON.parse(m)) }
}

test('the page gets the four methods it was promised, and nothing else', () => {
  const { window } = page()
  assert.deepEqual(Object.keys(window.HHFAndroid).sort(), ['appVersion', 'openFile', 'openSettings', 'saveFile'])
  for (const name of Object.keys(window.HHFAndroid)) assert.equal(typeof window.HHFAndroid[name], 'function')
})

test('saveFile sends the file as one save message', () => {
  const { window, sent, messages } = page()
  const result = window.HHFAndroid.saveFile('hhf-backup-2027-01-04.json', 'application/json', 'e30=')
  assert.equal(result, undefined)
  assert.equal(sent.length, 1)
  assert.equal(typeof sent[0], 'string')
  assert.deepEqual(messages()[0], { t: 'save', name: 'hhf-backup-2027-01-04.json', mime: 'application/json', data: 'e30=' })
})

test('openFile sends the file as one open message', () => {
  const { window, messages } = page()
  window.HHFAndroid.openFile('HHF2026-QQQM70-VTI30-Investor-Guide.pdf', 'application/pdf', 'JVBERi0=')
  assert.deepEqual(messages(), [
    { t: 'open', name: 'HHF2026-QQQM70-VTI30-Investor-Guide.pdf', mime: 'application/pdf', data: 'JVBERi0=' },
  ])
})

test('openSettings sends a settings message', () => {
  const { window, messages } = page()
  window.HHFAndroid.openSettings()
  assert.deepEqual(messages(), [{ t: 'settings' }])
})

test('appVersion answers at once, with the version the app wrote in', () => {
  const { window, sent } = page({ version: '1.2.3' })
  assert.equal(window.HHFAndroid.appVersion(), '1.2.3')
  assert.equal(sent.length, 0)
  // Whatever the version holds, it arrives as that string and not as script.
  const odd = '1.0"; window.pwned = true; "'
  const p = page({ version: odd })
  assert.equal(p.window.HHFAndroid.appVersion(), odd)
  assert.equal(p.window.pwned, undefined)
})

test('missing arguments become empty strings, and others become strings', () => {
  const { window, messages } = page()
  window.HHFAndroid.saveFile()
  window.HHFAndroid.saveFile(42, null, undefined)
  assert.deepEqual(messages(), [
    { t: 'save', name: '', mime: '', data: '' },
    { t: 'save', name: '42', mime: '', data: '' },
  ])
})

test('a large file crosses whole', () => {
  const { window, messages } = page()
  const data = 'QUJD'.repeat(150_000) // 600 000 characters, a little more than the guide
  window.HHFAndroid.openFile('guide.pdf', 'application/pdf', data)
  assert.equal(messages()[0].data.length, 600_000)
})

test('the page cannot replace or alter the object', () => {
  const { window, evaluate } = page()
  const original = window.HHFAndroid
  const saveFile = original.saveFile
  assert.throws(() => evaluate('window.HHFAndroid = {}'), { name: 'TypeError' })
  assert.throws(() => evaluate('window.HHFAndroid.saveFile = function () {}'), { name: 'TypeError' })
  // Deleting is refused too; whether that throws is the engine's business.
  try { evaluate('delete window.HHFAndroid') } catch { /* refused loudly */ }
  assert.equal(window.HHFAndroid, original)
  assert.equal(window.HHFAndroid.saveFile, saveFile)
  assert.ok(Object.isFrozen(window.HHFAndroid))
})

test('running the script twice changes nothing', () => {
  const p = page()
  const first = p.window.HHFAndroid
  p.run()
  assert.equal(p.window.HHFAndroid, first)
  p.window.HHFAndroid.openSettings()
  assert.equal(p.sent.length, 1)
})

test('a page without the port gets no HHFAndroid, as in a browser', () => {
  const { window } = page({ withPort: false })
  assert.equal(window.HHFAndroid, undefined)
})
