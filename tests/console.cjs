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
w.HTMLDialogElement.prototype.showModal = function () {
  this.open = true
}
w.HTMLDialogElement.prototype.close = function () {
  this.open = false
  this.onclose?.()
}
const profiles = [{ id: 'one', name: '家用', type: 'remote', host: 'test.invalid', hours: 6 }]
let activeID = 'one',
  profileRequest
w.fetch = async (path, opts) => {
  if (path === './manage' && opts.method === 'POST') {
    assert.equal(opts.headers['X-MiProxy'], 'test')
    const body = JSON.parse(opts.body)
    profileRequest = body
    if (body.action === 'profile-add') {
      profiles.push({
        id: 'two',
        name: body.name,
        type: body.source,
        hours: body.hours,
        conversion: body.content ? '节点链接 · 1 个节点' : '',
      })
    }
    if (body.action === 'profile-switch') activeID = body.id
    if (body.action === 'profile-delete')
      profiles.splice(
        profiles.findIndex((p) => p.id === body.id),
        1,
      )
    return { ok: true, status: 200, json: async () => ({ ok: true }) }
  }
  const data = {
    './manage': {
      online: true,
      auth: true,
      source: 'remote',
      profiles,
      activeID,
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
  w.location.hash = 'source'
  await wait()
  assert.equal($('profileList').children.length, 1)
  assert.equal($('quickSource').hidden, true)
  $('addSource').click()
  assert.equal($('profileDialog').open, true)
  $('profileName').value = '备用'
  $('url').value = 'https://test.invalid/sub?key=private'
  $('hours').value = '12'
  $('submitSource').click()
  await wait()
  assert.equal(profileRequest.action, 'profile-add')
  assert.equal(profileRequest.activate, false)
  assert.equal($('url').value, '')
  assert.equal($('profileList').children.length, 2)
  assert.equal($('quickSource').hidden, false)
  assert.equal($('provider').textContent, '家用')
  d.querySelector('.profileRow .primary').click()
  await wait()
  assert.equal(profileRequest.action, 'profile-switch')
  assert.equal($('provider').textContent, '备用')
  assert.ok(!d.querySelector('.profileRow.selected .removeProfile'))
  d.querySelectorAll('.profileRow.selected button')[1].click()
  assert.equal($('url').value, '')
  assert.equal($('hours').value, '12')
  $('cancelProfile').click()
  $('quickSource').value = 'one'
  $('quickSource').onchange()
  await wait()
  assert.equal(activeID, 'one')
  consent = false
  d.querySelector('.removeProfile').click()
  await wait()
  assert.equal(profiles.length, 2)
  consent = true
  d.querySelector('.removeProfile').click()
  await wait()
  assert.equal(profiles.length, 1)
  assert.equal($('quickSource').hidden, true)
  $('addSource').click()
  $('profileName').value = '粘贴'
  $('kind').value = 'paste'
  $('kind').onchange()
  assert.ok(!$('pasteLabel').hidden && $('remote').hidden && !$('url').required)
  $('pasteContent').value = 'trojan://private@demo.invalid:443#node'
  $('submitSource').click()
  await wait()
  assert.equal(profileRequest.source, 'snapshot')
  assert.match(profileRequest.content, /^trojan:/)
  assert.equal($('pasteContent').value, '')
  assert.match($('profileList').textContent, /1 个节点/)
  assert.ok(!$('profileList').textContent.includes('private'))
  d.querySelector('.removeProfile').click()
  await wait()
  console.log('PASS subscription list, add, edit dialog, quick switch, delete confirmation and privacy')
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
