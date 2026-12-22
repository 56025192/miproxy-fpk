// Offline management UI smoke test. Mock delay and connection requests, including disconnect confirmation.
const { JSDOM } = require('jsdom')
const fs = require('node:fs'),
  assert = require('node:assert/strict')
const dom = new JSDOM(fs.readFileSync('app/ui/index.html', 'utf8'), {
  url: 'https://nas.example/app/miproxy/',
  runScripts: 'outside-only',
  pretendToBeVisual: true,
})
const w = dom.window,
  d = w.document,
  $ = (id) => d.getElementById(id)
w.scrollTo = () => {}
let consent = true,
  copied,
  disconnected,
  rx = 24
w.confirm = () => consent
w.navigator.clipboard = { writeText: async (n) => (copied = n) }
const wait = () => new Promise((resolve) => setTimeout(resolve, 20))
w.setTimeout = (fn, ms) => {
  if (ms === 10000)
    setTimeout(() => {
      rx += 57
      fn()
    }, 1)
}
w.fetch = async (path, opts) => {
  const data = {
    './manage': {
      online: true,
      auth: true,
      source: 'none',
      mode: 'rule',
      port: 7890,
      tun: true,
      tunActive: true,
      token: 'test',
      tunStatus: {
        managerUID: 1005,
        coreUID: 1005,
        admin: true,
        device: true,
        configKnown: true,
        counters: true,
        rx,
        tx: 1,
        enabled: true,
        index: 3,
        link: true,
      },
    },
    './events': [],
    './api/version': { version: 'test' },
    './api/proxies': { proxies: { ABC: { name: 'ABC', type: 'Selector', all: ['z', 'a'], now: 'z' } } },
    './api/connections': {
      connections: ['Tun', 'HTTP'].map((type, i) => ({
        id: 'c' + i,
        metadata: { type, host: type + '.test', destinationPort: '443' },
        download: 100,
        upload: 2,
      })),
      downloadTotal: 1000,
      uploadTotal: 77,
    },
    './api/rules': {
      rules: [
        { type: 'DOMAIN', payload: 'abc.test', proxy: 'PROXY' },
        { type: 'MATCH', proxy: 'DIRECT' },
      ],
    },
  }
  if (path.startsWith('./api/group/ABC/delay?')) data[path] = { z: 99, a: 14 }
  if (opts.method === 'DELETE') {
    disconnected = path
    return { status: 204 }
  }
  if (!(path in data)) throw Error('unexpected request ' + path)
  return { ok: true, status: 200, json: async () => data[path] }
}
w.eval(fs.readFileSync('app/ui/console.js', 'utf8'))
;(async () => {
  await wait()
  assert.equal($('health').textContent, '内核运行中')
  $('qq').click()
  await wait()
  assert.equal(copied, '56025192')
  assert.equal(d.querySelector('.author a').href, 'https://gx3.cn/')
  w.location.hash = 'nodes'
  await wait()
  d.querySelector('#groups .row button').click()
  await wait()
  $('sort').value = 'delay'
  $('sort').onchange()
  assert.match(d.querySelector('.nodeGrid button').textContent, /14 ms/)
  w.location.hash = 'connections'
  await wait()
  $('pause').click()
  $('onlyTun').click()
  assert.equal($('flow').children.length, 1)
  assert.match($('flow').textContent, /Tun.test/)
  consent = false
  d.querySelector('#flow button').click()
  await wait()
  assert.equal(disconnected, undefined)
  consent = true
  d.querySelector('#flow button').click()
  await wait()
  assert.equal(disconnected, './api/connections/c0')
  $('rulesLoad').click()
  await wait()
  assert.equal($('rulesList').children.length, 2)
  $('ruleSearch').value = 'DIRECT'
  $('ruleSearch').oninput()
  assert.equal($('rulesList').children.length, 1)
  w.location.hash = 'logs'
  await wait()
  $('observe').click()
  await wait()
  assert.match($('observation').textContent, /57 B/)
  console.log(
    'PASS contacts, group delay and sorting, Tun filter, pause, cancel, disconnect, rules, TUN counters',
  )
})().finally(() => w.close())
