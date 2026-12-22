'use strict'
const $ = (id) => document.getElementById(id)
const text = (id, value) => {
  $(id).textContent = value
}
const el = (tag, value) => Object.assign(document.createElement(tag), { textContent: value })
const routes = ['overview', 'source', 'connections', 'nodes', 'settings']
const modeNames = { rule: '规则', global: '全局', direct: '直连' }
const help = {
  rule: '按分流规则为不同网站选择线路。',
  global: '所有代理流量使用 GLOBAL 策略组。',
  direct: '所有流量直接连接，不经过代理节点。',
}
let loaded = false,
  state,
  proxies = {},
  flows = [],
  page,
  last,
  toastTimer,
  pending = false
const samples = []
const zash = new URL('./zashboard/', location.href)
zash.search = new URLSearchParams({
  hostname: location.hostname,
  port: location.port || (location.protocol === 'https:' ? 443 : 80),
  secondaryPath: '/app/miproxy/api',
  disableUpgradeCore: '1',
})
$('zash').href = zash
for (let i = 0; i < 39; i++) {
  const p = document.createElementNS('http://www.w3.org/2000/svg', 'path')
  p.setAttribute(
    'd',
    'M-10 ' +
      (210 + i * 4) +
      ' C155 ' +
      (250 - i * 6) +
      ' 215 ' +
      (-140 + i * 12) +
      ' 332 ' +
      (98 + i * 3) +
      ' S465 ' +
      (193 - i * 8) +
      ' 510 ' +
      (8 + i * 3),
  )
  p.setAttribute('stroke', i % 4 ? '#a5f5c0' : '#d6ff76')
  p.setAttribute('opacity', 0.19 + 0.009 * i)
  p.setAttribute('fill', 'none')
  $('lines').append(p)
}
function toast(message) {
  clearTimeout(toastTimer)
  text('toast', message)
  $('toast').hidden = false
  toastTimer = setTimeout(() => ($('toast').hidden = true), 5000)
}
async function request(path, options = {}) {
  const r = await fetch('./' + path, { cache: 'no-store', credentials: 'same-origin', ...options })
  if (r.status === 204) return
  const data = await r.json().catch(() => null)
  if (!r.ok || !data)
    throw Error(
      data?.error ||
        data?.message ||
        (r.status === 403
          ? '请使用飞牛管理员账号重新打开页面'
          : '请求失败，请检查 MiProxy 服务（' + r.status + '）'),
    )
  return data
}
const sourceName = () =>
  ({ none: '未添加订阅', snapshot: '本地快照', local: 'NAS 文件', remote: state.host })[state.source] ||
  '待恢复'
function showState() {
  const s = state
  text('health', s.online ? '代理运行中' : '等待恢复')
  $('health').classList.toggle('good', s.online)
  text('brief', s.online ? '通过飞牛统一网关管理本机代理' : '管理页可用，代理服务尚未就绪')
  const msg = s.problem || s.warning
  $('notice').hidden = !msg
  text('message', msg || '')
  text('hint', s.repair ? '请在设置中重新设置认证，然后导入订阅。' : '')
  text('retry', s.repair ? '恢复设置' : '重试启动')
  $('retry').hidden = s.online
  text('routeType', modeNames[s.mode] + '模式')
  text('modeNote', help[s.mode])
  text('port', '混合端口  ·  ' + s.port)
  text('tunLabel', s.tunActive ? '虚拟网卡已启用' : s.tun ? '已请求，网卡未就绪' : '未开启')
  for (const b of document.querySelectorAll('[data-mode]')) {
    b.classList.toggle('active', s.mode === b.dataset.mode)
    b.disabled = !s.online
  }
  text('provider', sourceName())
  text('sourceInfo', '当前来源 · ' + sourceName())
  text('interval', s.source === 'remote' && s.hours ? '每 ' + s.hours + ' 小时' : '关闭')
  text(
    'updated',
    s.updated > 0 ? new Date(s.updated * 1000).toLocaleString('zh-CN', { hour12: false }) : '暂无',
  )
  $('refresh').hidden = !['remote', 'local'].includes(s.source)
  $('url').placeholder = s.source === 'remote' ? '已保存，留空沿用原地址' : 'https://…'
  text('capability', (s.root ? 'Root 模式' : '包用户模式') + ' · ' + (s.tunIssue || '设备和网络权限检查通过'))
  current()
}
function current() {
  const groups = Object.values(proxies).filter((p) => p.all && p.name !== 'GLOBAL')
  const g = state.mode === 'global' ? proxies.GLOBAL : groups.find((g) => g.type === 'Selector') || groups[0]
  const direct = state.mode === 'direct'
  text('current', !state.online ? '代理已停止' : direct ? 'DIRECT' : g?.now || '等待节点')
  text(
    'currentNote',
    !state.online
      ? '可在设置中检查并恢复'
      : direct
        ? '直连模式'
        : g
          ? g.name + ' · 当前选择'
          : '请添加 Clash 订阅',
  )
}
function formState() {
  const s = state
  $('kind').value = s.source === 'snapshot' ? 'snapshot' : 'remote'
  $('hours').value = String(s.hours)
  $('url').value = $('file').value = $('user').value = $('password').value = ''
  $('portInput').value = s.port
  $('tun').checked = !s.repair && s.tun
  $('tun').disabled = s.repair || (!!s.tunIssue && !s.tun)
  $('dns').value = s.dns || ''
  $('resetAuth').checked = false
  $('resetAuth').parentElement.hidden = !s.auth || s.repair
  text(
    'authState',
    s.repair
      ? '重新设置必须同时填写用户名和密码。'
      : s.auth
        ? '已启用认证。更换时请同时填写用户名和密码。'
        : '未启用认证。请勿将代理端口开放到公网。',
  )
  text('save', s.repair ? '重新设置并启动' : '保存设置')
  sourceType()
}
function sourceType() {
  const k = $('kind').value
  $('remote').hidden = k !== 'remote'
  $('upload').hidden = k !== 'snapshot'
  $('file').required = k === 'snapshot'
  text(
    'sourceHelp',
    k === 'none'
      ? '将移除当前订阅节点，保留直连和拒绝策略。'
      : '仅使用可信的 Clash YAML，最大 16 MiB。新配置通过检查后才会生效。',
  )
}
function route() {
  page = location.hash.slice(1)
  if (!routes.includes(page)) page = 'overview'
  for (const id of routes) $(id).hidden = page !== id
  for (const a of document.querySelectorAll('nav a')) a.classList.toggle('active', a.hash === '#' + page)
  if (state) {
    formState()
    if (page === 'connections') renderFlows()
    if (page === 'nodes') loadNodes().catch((e) => toast(e.message))
  }
}
function bytes(n) {
  let u = 0
  while (n >= 1024 && u < 4) {
    n /= 1024
    u++
  }
  return n.toFixed(u ? 1 : 0) + ' ' + ['B', 'KB', 'MB', 'GB', 'TB'][u]
}
function traffic(d) {
  const now = Date.now(),
    dt = last ? (now - last.now) / 1000 : 0
  const speed = (k) => (dt > 0 ? Math.max(0, (d[k] - last[k]) / dt) : 0)
  const down = speed('downloadTotal'),
    up = speed('uploadTotal')
  last = { now, downloadTotal: d.downloadTotal, uploadTotal: d.uploadTotal }
  flows = d.connections || []
  text('active', flows.length)
  text('down', bytes(down) + '/s')
  text('up', bytes(up) + '/s')
  text('total', '累计 ↓ ' + bytes(d.downloadTotal) + '   ↑ ' + bytes(d.uploadTotal))
  samples.push({ now, down, up })
  while (samples[0].now < now - 60000) samples.shift()
  const max = Math.max(1024, ...samples.flatMap((x) => [x.down, x.up]))
  const x = (t) => 620 * (1 - (now - t) / 60000)
  const points = (k) => samples.map((v) => x(v.now) + ',' + (126 - (v[k] * 116) / max)).join(' ')
  $('dl').setAttribute('points', points('down'))
  $('ul').setAttribute('points', points('up'))
  $('area').setAttribute('d', 'M' + x(samples[0].now) + ' 126 L' + points('down') + ' L620 126 Z')
  if (page === 'connections') renderFlows()
}
function renderFlows() {
  const query = $('search').value.toLowerCase()
  const list = $('flow')
  list.replaceChildren()
  for (const c of flows) {
    const m = c.metadata
    const title = (m.host || m.destinationIP) + ':' + m.destinationPort
    const desc = (c.chains || []).join(' · ') + '　↓ ' + bytes(c.download) + '　↑ ' + bytes(c.upload)
    if (!(title + desc).toLowerCase().includes(query)) continue
    const row = el('div', '')
    row.className = 'item'
    row.append(el('b', title), el('span', desc))
    list.append(row)
    if (list.childElementCount === 100) break
  }
  if (!list.children.length) list.append(el('p', query ? '没有匹配的连接' : '暂无活跃连接'))
  if (list.children.length === 100) list.append(el('p', '显示前 100 条，可搜索更多连接。'))
}
async function loadNodes() {
  proxies = state.online ? (await request('api/proxies')).proxies : {}
  current()
  const list = $('groups')
  list.replaceChildren()
  const groups = Object.values(proxies).filter((g) => Array.isArray(g.all) && g.all.length)
  groups.sort((a, b) => (b.name === 'GLOBAL') - (a.name === 'GLOBAL'))
  for (const g of groups) {
    if (g.name === 'GLOBAL' && state.mode !== 'global' && groups.length > 1) continue
    const card = el('article', ''),
      grid = el('div', '')
    card.className = 'card'
    card.append(
      el('h3', g.name),
      el('p', (g.type === 'Selector' ? '手动选择' : '自动策略') + ' · ' + g.all.length + ' 个选项'),
    )
    grid.className = 'nodeGrid'
    for (const name of g.all) {
      const b = el('button', name)
      b.disabled = g.type !== 'Selector'
      b.classList.toggle('active', g.now === name)
      b.append(el('small', g.now === name ? '✓ 已选择' : proxies[name]?.type || '节点'))
      b.onclick = () =>
        perform(async () => {
          await request('api/proxies/' + encodeURIComponent(g.name), {
            method: 'PUT',
            headers: { 'Content-Type': 'application/json', 'X-MiProxy': state.token },
            body: JSON.stringify({ name }),
          })
          await loadNodes()
          toast('已切换到 ' + name)
        })
      grid.append(b)
    }
    card.append(grid)
    list.append(card)
  }
  if (!list.children.length) list.append(el('p', state.online ? '请先导入订阅' : '请先恢复代理服务'))
}
async function sync(full = false) {
  state = await request('manage')
  showState()
  if (!state.online) {
    proxies = {}
    flows = []
    last = null
    loaded = false
    for (const k of ['active', 'down', 'up', 'total', 'version']) text(k, '—')
    if (page === 'connections') renderFlows()
    if (page === 'nodes') await loadNodes()
    return
  }
  if (full || !loaded) {
    text('version', 'mihomo ' + (await request('api/version')).version)
    await loadNodes()
    loaded = true
  }
  if (['overview', 'connections'].includes(page)) traffic(await request('api/connections'))
}
async function perform(work) {
  if (pending) return
  pending = true
  document.body.setAttribute('aria-busy', 'true')
  try {
    await work()
  } catch (e) {
    toast(e.message)
  } finally {
    pending = false
    document.body.removeAttribute('aria-busy')
  }
}
async function save(data) {
  toast('正在检查并应用…')
  await request('manage', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-MiProxy': state.token },
    body: JSON.stringify(data),
  })
  await sync(true)
  formState()
  toast(state.online ? '已应用' : '正在尝试启动，请稍候')
}
$('subForm').onsubmit = (e) => {
  e.preventDefault()
  perform(async () => {
    const source = $('kind').value
    if (source === 'none' && !confirm('确认停用当前订阅？')) return
    const file = $('file').files[0]
    if (file?.size > 16777216) throw Error('请选择不超过 16 MiB 的文件')
    await save({
      action: 'source',
      source,
      url: $('url').value,
      hours: +$('hours').value,
      content: source === 'snapshot' ? await file.text() : '',
    })
  })
}
$('preferences').onsubmit = (e) => {
  e.preventDefault()
  if (state.repair && !confirm('将使用新认证和普通直连配置启动，旧文件保留在升级备份中。确认继续？')) return
  if ($('tun').checked && !state.tun && !confirm('开启 TUN 会改变本机网络路由，可能影响远程访问。确认开启？'))
    return
  if ($('resetAuth').checked && !confirm('允许局域网设备免密使用代理？')) return
  perform(() =>
    save({
      action: state.repair ? 'recover' : 'settings',
      allowReset: state.repair,
      port: +$('portInput').value,
      user: $('user').value,
      password: $('password').value,
      clearAuth: $('resetAuth').checked,
      tun: $('tun').checked,
      dns: $('dns').value.trim(),
    }),
  )
}
$('kind').onchange = sourceType
$('search').oninput = renderFlows
$('refresh').onclick = () => perform(() => save({ action: 'refresh' }))
$('reload').onclick = () => perform(loadNodes)
$('retry').onclick = () =>
  state?.repair
    ? (location.hash = 'settings')
    : state
      ? perform(() => save({ action: 'retry' }))
      : location.reload()
for (const b of document.querySelectorAll('[data-go]')) b.onclick = () => (location.hash = b.dataset.go)
for (const b of document.querySelectorAll('[data-mode]'))
  b.onclick = () => perform(() => save({ action: 'mode', mode: b.dataset.mode }))
window.onhashchange = route
route()
async function poll() {
  if (!pending && !document.hidden) {
    const initial = !state
    try {
      await sync(initial)
      if (initial) formState()
    } catch (e) {
      text('health', '连接中断')
      $('health').classList.remove('good')
      $('notice').hidden = false
      text('message', e.message)
      text('hint', '请检查飞牛登录状态。页面将自动重连。')
    }
  }
  setTimeout(poll, 2000)
}
poll()
