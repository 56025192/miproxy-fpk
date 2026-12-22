'use strict'
const $ = (id) => document.getElementById(id)
const text = (id, value) => {
  $(id).textContent = value
}
const el = (tag, value) => Object.assign(document.createElement(tag), { textContent: value })
const routes = ['overview', 'source', 'connections', 'nodes', 'settings', 'logs']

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
const icons = {
  plus: 'M12 5v14M5 12h14',
  close: 'M6 6l12 12M6 18 18 6',
  home: 'M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z',
  globe: 'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0ZM2 12h20M12 2q-8 10 0 20 8-10 0-20',
  activity: 'M2 12h5l3-9 4 18 3-9h5',
  rss: 'M4 4a16 16 0 0 1 16 16M4 10a10 10 0 0 1 10 10M7 18a1.5 1.5 0 1 1-3 0 1.5 1.5 0 1 1 3 0',
  logs: 'M5 3h14a1 1 0 0 1 1 1v16a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1ZM8 8h8M8 12h8M8 16h5',
  settings:
    'm9 4 1-2h4l1 2 2.4 1.4 2.2-.1 2 3.4L20 11v2l1.6 2.3-2 3.4-2.2-.1L15 20l-1 2h-4l-1-2-2.4-1.4-2.2.1-2-3.4L4 13v-2L2.4 8.7l2-3.4 2.2.1ZM15.5 12a3.5 3.5 0 1 1-7 0 3.5 3.5 0 1 1 7 0',
  layers: 'm2 8 10-5 10 5-10 5zM2 12l10 5 10-5M2 16l10 5 10-5',
  external: 'M10 5H5a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-5M14 3h7v7M21 3 10 14',
  cube: 'm12 2 9 5v10l-9 5-9-5V7zM3 7l9 5 9-5M12 12v10',
  chip: 'M5 5h14v14H5zM9 9h6v6H9zM9 2v3m6-3v3M9 19v3m6-3v3M2 9h3m-3 6h3M19 9h3m-3 6h3',
  moon: 'M21 13A9 9 0 0 1 11 3a9 9 0 1 0 10 10Z',
  sun: 'M16 12a4 4 0 1 1-8 0 4 4 0 1 1 8 0M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M19 5l-1.5 1.5m-11 11L5 19',
  refresh: 'M21 10a9 9 0 0 0-15-5L3 8m0-5v5h5M3 14a9 9 0 0 0 15 5l3-3m0 5v-5h-5',
  pin: 'M20 10q0 5-8 12Q4 15 4 10a8 8 0 1 1 16 0M15 10a3 3 0 1 1-6 0 3 3 0 1 1 6 0',
  route:
    'M7 18a2 2 0 1 1-4 0 2 2 0 1 1 4 0M21 6a2 2 0 1 1-4 0 2 2 0 1 1 4 0M7 18h10a3 3 0 1 0 0-6H7a3 3 0 1 1 0-6h10',
  forward: 'm3 10 18-7-7 18-3-8zM11 13 21 3',
  shield: 'M12 2 3.5 5.5v6Q4 18 12 22q8-4 8.5-10.5v-6zM8 12l3 3 5-6',
  down: 'M12 3v17m-7-7 7 7 7-7',
  up: 'M12 21V4m-7 7 7-7 7 7',
  arrow: 'M4 12h16m-6-6 6 6-6 6',
  chevron: 'm9 5 7 7-7 7',
  check: 'm4 12 5 5L20 6',
  download: 'M12 3v12m-5-5 5 5 5-5M4 15v5h16v-5',
  port: 'M3 5h18v14H3zM7 19v-6h10v6M8 9v1m4-1v1m4-1v1',
  lock: 'M6 10h12a2 2 0 0 1 2 2v7a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2v-7a2 2 0 0 1 2-2ZM8 10V7a4 4 0 0 1 8 0v3M12 14v3',
}
function svg(parent, tag, attrs) {
  const elem = document.createElementNS('http://www.w3.org/2000/svg', tag)
  for (const [k, v] of Object.entries(attrs)) elem.setAttribute(k, v)
  parent.append(elem)
  return elem
}
function icon(holder, name) {
  const s = svg(holder, 'svg', {
    class: 'symbol',
    viewBox: '0 0 24 24',
    fill: 'none',
    stroke: 'currentColor',
    'stroke-width': '1.8',
    'stroke-linejoin': 'round',
    'stroke-linecap': 'round',
    'aria-hidden': 'true',
  })
  svg(s, 'path', { d: icons[name] })
  holder.prepend(s)
}
for (const e of document.querySelectorAll('[data-icon]')) icon(e, e.dataset.icon)
for (let i = 0; i < 8; i++) {
  const a = (i * Math.PI) / 16
  svg($('meridians'), 'ellipse', { cx: 206, cy: 135, rx: 117 * Math.sin(a), ry: 117 })
  for (const sign of [-1, 1])
    svg($('meridians'), 'ellipse', {
      cx: 206,
      cy: 135 + sign * 111 * Math.sin(a),
      rx: 117 * Math.cos(a),
      ry: 24 * Math.cos(a),
    })
}
for (const [cx, cy] of [
  [170, 111],
  [290, 63],
  [251, 114],
  [114, 139],
  [274, 199],
]) {
  svg($('beacons'), 'circle', { cx, cy, r: 15, fill: 'url(#glow)' })
  svg($('beacons'), 'circle', { cx, cy, r: 3.3, fill: 'white' })
}
function theme(dark) {
  document.documentElement.classList.toggle('dark', dark)
  $('theme').replaceChildren()
  icon($('theme'), dark ? 'sun' : 'moon')
}
try {
  theme(localStorage.getItem('mi-theme') === 'dark')
} catch {}
$('theme').onclick = () => {
  const dark = !document.documentElement.classList.contains('dark')
  theme(dark)
  try {
    localStorage.setItem('mi-theme', dark ? 'dark' : 'light')
  } catch {}
}
for (const a of document.querySelectorAll('.outside a')) {
  const clone = a.cloneNode(true)
  clone.removeAttribute('id')
  $('extra').append(clone)
}

$('qq').onclick = async () => {
  try {
    await navigator.clipboard.writeText('56025192')
    toast('已复制陈先生的 QQ 号')
  } catch {
    prompt('请复制陈先生的 QQ 号', '56025192')
  }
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
let events = []
const many = (selector, fn) => document.querySelectorAll(selector).forEach(fn)
const setMany = (selector, value) => many(selector, (e) => (e.textContent = value))
let observing = false
$('observe').onclick = async () => {
  if (!state?.tunActive || observing) return
  observing = true
  $('observe').disabled = true
  try {
    const first = await request('manage')
    const a = first.tunStatus
    if (!first.tunActive || !a.counters) throw Error('请先确认 TUN 网卡在线且计数可读。')
    text('observation', '正在检测，请在 NAS 上发起一次网络请求。')
    await new Promise((resolve) => setTimeout(resolve, 10000))
    const end = await request('manage')
    const b = end.tunStatus
    if (
      !end.tunActive ||
      !b.counters ||
      first.token !== end.token ||
      a.index !== b.index ||
      b.rx < a.rx ||
      b.tx < a.tx
    )
      throw Error('网卡状态发生变化，请重新检测。')
    const rx = b.rx - a.rx,
      tx = b.tx - a.tx
    text(
      'observation',
      rx || tx
        ? '检测期间新增接收 ' +
            bytes(rx) +
            '，发送 ' +
            bytes(tx) +
            '。在「连接」选择「只看 TUN」核对实际线路。'
        : '未观察到新增流量。请在 NAS 上发起请求后重试，空闲时流量可能为零。',
    )
  } catch (e) {
    text('observation', e.message)
  } finally {
    observing = false
    $('observe').disabled = !state?.tunActive || !state.tunStatus.counters
  }
}
function diagnose(s) {
  const t = s.tunStatus
  $('observe').disabled = observing || !s.tunActive || !t.counters
  if (!s.tunActive && !observing) text('observation', '')
  const seen = t.counters && t.tx + t.rx > 0
  let label = '未开启',
    detail = s.tunIssue || '权限就绪，开启后接管 NAS 本机流量'
  if (!s.online) {
    label = '内核离线'
    detail = '请先恢复代理服务'
  } else if (s.tunActive) {
    label = seen ? '已开启 · 有流量' : '已开启'
    detail = seen
      ? '网卡累计收发 ' + bytes(t.rx + t.tx)
      : t.counters
        ? '网卡在线，暂未观察到流量'
        : '网卡在线，无法读取流量计数'
  } else if (s.tun || t.enabled || t.link) {
    label = '尚未确认'
    detail = s.tunIssue || '内核与网卡状态不一致，请查看诊断'
  } else if (!t.configKnown) {
    label = '状态未知'
    detail = '暂时无法读取内核配置'
  } else if (s.tunIssue) {
    label = '暂不可用'
  }
  setMany('[data-tun-label]', label)
  setMany('[data-tun-detail]', detail)
  if (s.online && !s.tunActive && s.tunIssue && !t.admin && t.coreUID >= 0)
    many('.tunCard [data-tun-detail]', (e) => (e.textContent = 'mihomo 未获得网络管理权限'))
  many('[data-tun]', (b) => {
    b.setAttribute('aria-checked', String(s.tun))
    b.disabled = s.repair || !s.online || (!s.tun && !!s.tunIssue)
    b.title = b.disabled ? detail : s.tun ? '关闭 TUN' : '开启 TUN'
  })
  $('checkGrid').replaceChildren()
  for (const [key, ok, yes, no] of [
    ['网络管理权限', t.admin, '已授权', t.coreUID < 0 ? '未知' : '未授权'],
    ['TUN 设备', t.device, '可读写', '无法打开'],
    ['内核 TUN', t.enabled, '已启用', t.configKnown ? '已关闭' : '未知'],
    ['miproxy 网卡', t.link, '在线', '未就绪'],
  ]) {
    const box = el('div', ''),
      b = el('b', ok ? yes : no)
    if (ok) {
      b.className = 'green'
      icon(b, 'check')
    }
    box.append(el('small', key), b)
    $('checkGrid').append(box)
  }
  text(
    'uid',
    '管理服务 UID ' +
      t.managerUID +
      '　·　mihomo UID ' +
      (t.coreUID < 0 ? '未知' : t.coreUID) +
      '　·　管理服务未持有网络管理权限',
  )
  text(
    'evidence',
    s.tunActive
      ? (t.counters ? '网卡接收 ' + bytes(t.rx) + '，发送 ' + bytes(t.tx) + '。' : '') +
          '在 NAS 上发起新的网络请求，观察收发数字是否增长。分流结果请到「连接」查看。'
      : s.tunIssue
        ? '标准版不主动申请网络管理权限。本地 TUN 版还需要系统允许授权并提供 /dev/net/tun。'
        : '开启 TUN 会改变本机路由和 DNS，请先确认可以从局域网恢复访问。',
  )
}
function filtered() {
  const f = $('filter').value
  return events.filter((e) => !f || (f === 'errors' ? e.level !== 'info' : e.category === f))
}
function renderEvents() {
  for (const [id, items] of [
    ['recent', events.slice(0, 3)],
    ['events', filtered()],
  ]) {
    const list = $(id),
      frag = document.createDocumentFragment()
    for (const e of items) {
      const row = el('div', ''),
        date = new Date(e.time * 1000)
      const time = date.toLocaleTimeString('zh-CN', { hour12: false })
      row.className = 'entry ' + e.level
      row.append(
        el(
          'time',
          (id === 'events'
            ? date.toLocaleDateString('zh-CN', { month: '2-digit', day: '2-digit' }) + ' '
            : '') + time,
        ),
        el('b', e.category),
        el('span', e.message),
      )
      frag.append(row)
    }
    if (!items.length) frag.append(el('p', '暂无相关事件'))
    list.replaceChildren(frag)
  }
  $('export').disabled = !filtered().length
}
$('filter').onchange = renderEvents
$('export').onclick = () => {
  const lines = filtered().map(
    (e) => new Date(e.time * 1000).toISOString() + ' [' + e.level + '] ' + e.category + ' ' + e.message,
  )
  const a = el('a', '')
  a.href = URL.createObjectURL(new Blob([lines.join('\n')], { type: 'text/plain;charset=utf-8' }))
  a.download = 'MiProxy-events.txt'
  a.click()
  setTimeout(() => URL.revokeObjectURL(a.href), 3000)
}
function showState() {
  const s = state
  text('health', s.online ? '内核运行中' : '等待恢复')
  $('health').classList.toggle('good', s.online)
  const msg = s.problem || s.warning
  $('notice').hidden = !msg
  text('message', msg || '')
  text('hint', s.repair ? '请在设置中重新设置认证，然后导入订阅。' : '')
  text('retry', s.repair ? '恢复设置' : '重试启动')
  $('retry').hidden = s.online
  text('port', 'HTTP / SOCKS5 · ' + s.port)
  text('authStatus', s.auth ? '已启用' : '未启用')
  many('[data-mode]', (b) => {
    b.classList.toggle('active', s.mode === b.dataset.mode)
    b.setAttribute('aria-pressed', String(s.mode === b.dataset.mode))
    b.disabled = !s.online
    b.title = help[b.dataset.mode]
  })
  renderProfiles(s)
  diagnose(s)
  current()
}

function current() {
  const groups = Object.values(proxies).filter((p) => p.all && p.name !== 'GLOBAL')
  const g = state.mode === 'global' ? proxies.GLOBAL : groups.find((g) => g.type === 'Selector') || groups[0]
  const direct = state.mode === 'direct'
  text('current', !state.online ? '代理已停止' : direct ? 'DIRECT' : g?.now || '等待节点')
  text(
    'currentNote',
    !state.online ? '可在设置中检查并恢复' : direct ? '直连模式' : g ? g.name : '请添加订阅',
  )
}
function formState() {
  const s = state
  $('user').value = $('password').value = ''
  $('portInput').value = s.port

  $('dns').value = s.dns || ''
  $('dnsBox').open = !!s.dns
  $('resetAuth').checked = false
  $('resetAuth').parentElement.hidden = !s.auth || s.repair
  text(
    'authState',
    s.repair ? '重新设置必须同时填写用户名和密码。' : s.auth ? '已启用' : '未启用，请勿开放到公网',
  )
  text('save', s.repair ? '重新设置并启动' : '保存设置')
}

let editing = null,
  profileKey
function renderProfiles(s) {
  const items = s.profiles || []
  const key = JSON.stringify([items, s.activeID, s.repair])
  if (key === profileKey) return
  profileKey = key
  const active = items.find((p) => p.id === s.activeID)
  text('provider', active?.name || (items.length ? '已停用' : '未添加订阅'))
  const quick = $('quickSource')
  quick.hidden = s.repair || (items.length < 2 && !!active) || !items.length
  quick.replaceChildren()
  const placeholder = el('option', '切换订阅')
  placeholder.value = ''
  placeholder.disabled = true
  quick.append(placeholder)
  for (const p of items) {
    const option = el('option', (p.id === s.activeID ? '✓ ' : '') + p.name)
    option.value = p.id
    option.disabled = p.id === s.activeID
    quick.append(option)
  }
  quick.value = ''
  $('addSource').disabled = !!s.repair
  text('profileCount', items.length + ' 个')
  text(
    'subscriptionHint',
    s.repair
      ? '请先在设置中恢复配置。'
      : !items.length
        ? '添加订阅地址、上传文件或粘贴节点，首个订阅将自动启用。'
        : active
          ? '切换时直接使用已验证的缓存。只有使用中的远程订阅会自动刷新。'
          : '订阅均已停用，可选择一个订阅恢复使用。',
  )
  const list = $('profileList')
  list.replaceChildren()
  for (const p of items) {
    const selected = p.id === s.activeID
    const row = el('div', ''),
      info = el('div', ''),
      title = el('h3', p.name),
      actions = el('div', '')
    row.className = 'profileRow' + (selected ? ' selected' : '')
    if (selected) title.append(el('span', '使用中'))
    const refresh =
      p.type === 'remote' && p.hours
        ? selected
          ? '每 ' + p.hours + ' 小时刷新'
          : '启用后每 ' + p.hours + ' 小时刷新'
        : ''
    const type = { remote: p.host || '远程订阅', snapshot: '本地快照', local: 'NAS 文件' }[p.type]
    info.append(title, el('p', [type, p.conversion, refresh].filter(Boolean).join(' · ')))
    if (p.updated > 0)
      info.append(
        el('small', '缓存更新于 ' + new Date(p.updated * 1000).toLocaleString('zh-CN', { hour12: false })),
      )
    actions.className = 'profileActions'
    function add(label, handler, style = '') {
      const b = el('button', label)
      b.className = style
      b.disabled = !!s.repair
      b.onclick = handler
      actions.append(b)
    }
    if (!selected) add('切换', () => switchProfile(p.id), 'primary')
    if (p.type !== 'snapshot')
      add('刷新', () =>
        perform(() => save({ action: 'profile-refresh', id: p.id }, '已刷新「' + p.name + '」')),
      )
    add('编辑', () => openProfile(p))
    if (selected)
      add('停用', () => {
        if (confirm('停用「' + p.name + '」后将使用默认直连配置，已保存的订阅会保留。继续吗？'))
          perform(() => save({ action: 'profile-pause', id: p.id }, '已停用订阅'))
      })
    else
      add(
        '删除',
        () => {
          if (confirm('删除「' + p.name + '」及其订阅缓存？此操作无法撤销。'))
            perform(() => save({ action: 'profile-delete', id: p.id }, '已删除订阅'))
        },
        'removeProfile',
      )
    row.append(info, actions)
    list.append(row)
  }
}
function switchProfile(id) {
  const p = state.profiles.find((p) => p.id === id)
  if (p) perform(() => save({ action: 'profile-switch', id }, '已切换到「' + p.name + '」'))
}
$('quickSource').onchange = () => {
  const id = $('quickSource').value
  $('quickSource').value = ''
  switchProfile(id)
}
function openProfile(p = null) {
  if (pending || !state || state.repair) return
  editing = p
  $('subForm').reset()
  $('sourceError').hidden = true
  $('profileName').value = p?.name || ''
  $('kindLabel').hidden = !!p && p.type !== 'snapshot'
  $('kind').options[0].disabled = !!p && p.type === 'snapshot'
  $('kind').value = p?.type || 'remote'
  $('url').placeholder = p ? '留空沿用原地址' : 'https://… 或单个节点链接'
  const hours = String(p?.hours || 0)
  if (!Array.from($('hours').options).some((o) => o.value === hours))
    $('hours').add(new Option('每 ' + hours + ' 小时', hours))
  $('hours').value = hours
  $('activateLabel').hidden = !!p || !state.profiles?.length
  text('profileTitle', p ? '编辑订阅' : '添加订阅')
  text('submitSource', p ? '保存修改' : state.profiles?.length ? '保存订阅' : '保存并启用')
  sourceType()
  $('profileDialog').showModal()
  $('profileName').focus()
}
$('addSource').onclick = () => openProfile()
$('cancelProfile').onclick = $('closeProfile').onclick = () => $('profileDialog').close()
$('profileDialog').onclose = () => {
  $('subForm').reset()
  editing = null
}
$('profileDialog').oncancel = (e) => {
  if ($('submitSource').disabled) e.preventDefault()
}
function selectedKind() {
  return editing && editing.type !== 'snapshot' ? editing.type : $('kind').value
}
function sourceType() {
  const k = selectedKind()
  $('remote').hidden = k !== 'remote'
  $('upload').hidden = k !== 'snapshot'
  $('pasteLabel').hidden = k !== 'paste'
  $('pasteContent').required = !editing && k === 'paste'
  const single =
    !editing &&
    /^(?!https?:|clash(?:meta)?:|sing-box:|sub:|shadowrocket:)[a-z0-9+]+:\/\//i.test($('url').value.trim())
  $('hours').parentElement.hidden = single
  $('file').required = !editing && k === 'snapshot'
  $('url').required = !editing && k === 'remote'
  text(
    'sourceHelp',
    k === 'local'
      ? '在应用中心的配置向导中设置 NAS 文件路径。'
      : k === 'remote'
        ? single
          ? '单个节点会保存为本地快照，无法定时刷新。'
          : '在 NAS 上自动识别并转换 Clash、Base64、节点列表和常见 JSON 等格式。'
        : '支持节点链接、Base64、Clash 和常见 JSON，最大 16 MiB。' +
          (editing ? '留空保留原快照。' : '保存为本地快照。'),
  )
}
function route() {
  page = location.hash.slice(1)
  if (!routes.includes(page)) page = 'overview'
  for (const id of routes) $(id).hidden = page !== id
  for (const a of document.querySelectorAll('nav a')) a.classList.toggle('active', a.hash === '#' + page)
  text('heading', document.querySelector('nav a.active').textContent)
  window.scrollTo(0, 0)
  if (state) {
    if (page === 'source' || page === 'settings') formState()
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
  if (!paused) flows = d.connections || []
  text('active', d.connections?.length || 0)
  for (const [key, value] of [
    ['down', down],
    ['up', up],
  ]) {
    const [num, unit] = bytes(value).split(' ')
    text(key, num)
    text(key + 'Unit', unit + '/s')
  }
  text('total', '累计 ↓ ' + bytes(d.downloadTotal) + '   ↑ ' + bytes(d.uploadTotal))
  samples.push({ now, down, up })
  while (samples[0].now < now - 60000) samples.shift()
  const max = Math.max(1024, ...samples.flatMap((x) => [x.down, x.up]))
  const x = (t) => 620 * (1 - (now - t) / 60000)
  const points = (k) => samples.map((v) => x(v.now) + ',' + (121 - (v[k] * 114) / max)).join(' ')
  $('dl').setAttribute('points', points('down'))
  $('ul').setAttribute('points', points('up'))
  $('area').setAttribute('d', 'M' + x(samples[0].now) + ' 122 L' + points('down') + ' L620 122 Z')
  if (page === 'connections') renderFlows()
}
let paused = false,
  onlyTun = false,
  rules = []
function toggle(id, active) {
  $(id).setAttribute('aria-pressed', String(active))
}
$('pause').onclick = () => {
  paused = !paused
  toggle('pause', paused)
  text('pause', paused ? '继续刷新' : '暂停刷新')
  if (!paused) perform(() => sync())
  renderFlows()
}
$('onlyTun').onclick = () => {
  onlyTun = !onlyTun
  toggle('onlyTun', onlyTun)
  renderFlows()
}
function renderRules() {
  const q = $('ruleSearch').value.trim().toLowerCase()
  const list = $('rulesList')
  list.replaceChildren()
  let count = 0
  for (const [i, r] of rules.entries()) {
    const label = [r.type, r.payload].filter(Boolean).join(' · ')
    if (![label, r.proxy].join(' ').toLowerCase().includes(q)) continue
    if (++count > 100) continue
    const row = el('div', '')
    row.className = 'item'
    row.append(el('span', i + 1 + '　' + label), el('b', r.proxy))
    list.append(row)
  }
  text('ruleCount', '分流规则 · ' + count)
  if (!count || count > 100)
    list.append(el('p', count ? '按匹配顺序显示前 100 条，可搜索其他规则。' : '没有匹配的规则'))
}
$('ruleSearch').oninput = renderRules
$('rulesLoad').onclick = () =>
  perform(async () => {
    rules = (await request('api/rules')).rules || []
    $('ruleSearch').hidden = false
    text('rulesLoad', '刷新规则')
    renderRules()
  })
function renderFlows() {
  const query = $('search').value.toLowerCase()
  let count = 0
  const list = $('flow')
  list.replaceChildren()
  for (const c of flows) {
    const m = c.metadata
    if (onlyTun && m.type?.toLowerCase() !== 'tun') continue
    const title = (m.host || m.destinationIP) + ':' + m.destinationPort
    const desc =
      [m.type, m.network, m.sourceIP, c.rule, c.rulePayload].filter(Boolean).join(' · ') +
      '  ' +
      (c.chains || []).join(' · ') +
      '　↓ ' +
      bytes(c.download) +
      '　↑ ' +
      bytes(c.upload)
    if (!(title + desc).toLowerCase().includes(query)) continue
    if (++count > 100) continue
    const row = el('div', ''),
      content = el('div', '')
    row.className = 'item'
    content.append(el('b', title), el('span', desc))
    row.append(content)
    if (c.id) {
      const close = el('button', '断开')
      close.className = 'link'
      close.setAttribute('aria-label', '断开 ' + title)
      close.onclick = () =>
        perform(async () => {
          if (!confirm('断开与 ' + title + ' 的这条连接？')) return
          await request('api/connections/' + encodeURIComponent(c.id), {
            method: 'DELETE',
            headers: { 'X-MiProxy': state.token },
          })
          flows = flows.filter((item) => item.id !== c.id)
          renderFlows()
          toast('已请求断开连接')
        })
      row.append(close)
    }
    list.append(row)
  }
  text('flowCount', (paused ? '已暂停' : '活跃连接') + ' · ' + count)
  if (!list.children.length) list.append(el('p', query ? '没有匹配的连接' : '暂无活跃连接'))
  if (count > 100) list.append(el('p', '显示前 100 条，可搜索更多连接。'))
}
async function loadNodes() {
  proxies = state.online ? (await request('api/proxies')).proxies : {}
  current()
  renderNodes()
}
$('sort').onchange = renderNodes
const measured = new Map()
function renderNodes() {
  const query = $('nodeSearch').value.trim().toLowerCase()
  const list = $('groups')
  list.replaceChildren()
  const groups = Object.values(proxies).filter((g) => Array.isArray(g.all) && g.all.length)
  groups.sort((a, b) => (b.name === 'GLOBAL') - (a.name === 'GLOBAL'))
  for (const g of groups) {
    if (g.name === 'GLOBAL' && state.mode !== 'global' && groups.length > 1) continue
    const names = g.all.filter(
      (name) => !query || g.name.toLowerCase().includes(query) || name.toLowerCase().includes(query),
    )
    if (!names.length) continue
    const card = el('article', ''),
      grid = el('div', '')
    card.className = 'card'
    const header = el('div', ''),
      info = el('div', ''),
      test = el('button', '整组测速')
    header.className = 'row'
    info.append(
      el('h3', g.name),
      el('p', (g.type === 'Selector' ? '手动选择' : '自动策略') + ' · ' + g.all.length + ' 个选项'),
    )
    icon(test, 'activity')
    test.onclick = () =>
      perform(async () => {
        if (
          !confirm('通过「' + g.name + '」的所有节点访问 www.gstatic.com 检测延迟，会消耗少量流量。继续吗？')
        )
          return
        test.disabled = true
        test.textContent = '测速中…'
        try {
          const query = new URLSearchParams({ url: 'https://www.gstatic.com/generate_204', timeout: '5000' })
          const result = await request('api/group/' + encodeURIComponent(g.name) + '/delay?' + query)
          measured.set(g.name, result)
          renderNodes()
          toast('测速完成，可选择「延迟优先」排序')
        } finally {
          test.disabled = false
          test.textContent = '整组测速'
        }
      })
    header.append(info, test)
    card.append(header)
    const results = measured.get(g.name)
    const delay = (name) => (results ? results[name] : proxies[name]?.history?.at(-1)?.delay)
    if ($('sort').value === 'delay') names.sort((a, b) => (delay(a) || Infinity) - (delay(b) || Infinity))
    grid.className = 'nodeGrid'
    for (const name of names) {
      const b = el('button', name)
      b.disabled = g.type !== 'Selector'
      b.classList.toggle('active', g.now === name)
      const ms = delay(name)
      const latency = ms > 0 ? ms + ' ms' : results || ms === 0 ? '无响应' : '未测速'
      b.append(el('small', (g.now === name ? '✓ 已选择' : proxies[name]?.type || '节点') + ' · ' + latency))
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
  if (!list.children.length)
    list.append(el('p', query ? '没有匹配的节点' : state.online ? '请先导入订阅' : '请先恢复代理服务'))
}
async function sync(full = false) {
  const latest = await request('manage')
  if (!full && pending) return
  if (
    latest.token !== state?.token ||
    !latest.online ||
    state?.updated !== latest.updated ||
    state?.activeID !== latest.activeID ||
    full
  ) {
    loaded = false
    measured.clear()
    rules = []
    $('rulesList').replaceChildren()
    $('ruleSearch').hidden = true
    text('rulesLoad', '查看规则')
    text('ruleCount', '分流规则')
    if (!latest.online || latest.token !== state?.token) {
      paused = false
      toggle('pause', false)
      text('pause', '暂停刷新')
    }
  }
  $('rulesLoad').disabled = !latest.online
  state = latest
  showState()
  if (full || page === 'overview' || page === 'logs') {
    const items = await request('events')
    if (full || JSON.stringify(items) !== JSON.stringify(events)) {
      events = items
      renderEvents()
    }
  }
  if (!state.online) {
    proxies = {}
    flows = []
    last = null
    loaded = false
    samples.length = 0
    for (const line of ['ul', 'dl']) $(line).removeAttribute('points')
    $('area').removeAttribute('d')
    text('upUnit', '')
    text('downUnit', '')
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
  if (page === 'overview' || (page === 'connections' && !paused)) traffic(await request('api/connections'))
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
async function save(data, success) {
  toast('正在检查并应用…')
  await request('manage', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-MiProxy': state.token },
    body: JSON.stringify(data),
  })
  await sync(true)
  if (data.action !== 'tun') formState()
  toast(success || (state.online ? '已应用' : '正在尝试启动，请稍候'))
}
$('subForm').onsubmit = (e) => {
  e.preventDefault()
  perform(async () => {
    const kind = selectedKind()
    const source = kind === 'paste' ? 'snapshot' : kind
    const file = kind === 'snapshot' ? $('file').files[0] : null
    $('sourceError').hidden = true
    const buttons = [$('submitSource'), $('cancelProfile'), $('closeProfile')]
    for (const b of buttons) b.disabled = true
    const label = $('submitSource').textContent
    text('submitSource', '正在校验…')
    try {
      if (file && (!file.size || file.size > 16777216)) throw Error('请选择非空且不超过 16 MiB 的文件')
      const name = $('profileName').value.trim()
      await save(
        {
          action: editing ? 'profile-edit' : 'profile-add',
          id: editing?.id,
          name,
          source,
          url: source === 'remote' ? $('url').value.trim() : '',
          hours: source === 'remote' ? +$('hours').value : 0,
          content: file ? await file.text() : kind === 'paste' ? $('pasteContent').value.trim() : '',
          activate: !editing && $('activateSource').checked,
        },
        '已保存「' + name + '」',
      )
      $('profileDialog').close()
    } catch (err) {
      $('toast').hidden = true
      text('sourceError', err.message)
      $('sourceError').hidden = false
    } finally {
      for (const b of buttons) b.disabled = false
      text('submitSource', label)
    }
  })
}
$('preferences').onsubmit = (e) => {
  e.preventDefault()
  if (state.repair && !confirm('将使用新认证和普通直连配置启动，旧文件保留在升级备份中。确认继续？')) return

  if ($('resetAuth').checked && !confirm('允许局域网设备免密使用代理？')) return
  perform(() =>
    save({
      action: state.repair ? 'recover' : 'settings',
      allowReset: state.repair,
      port: +$('portInput').value,
      user: $('user').value,
      password: $('password').value,
      clearAuth: $('resetAuth').checked,
      tun: !state.repair && state.tun,
      dns: $('dns').value.trim(),
    }),
  )
}
$('nodeSearch').oninput = renderNodes
$('cancel').onclick = formState
$('sync').onclick = () =>
  perform(async () => {
    await sync(true)
    toast('已刷新状态')
  })
many('[data-tun]', (b) => {
  b.onclick = () => {
    if (
      !state.tun &&
      !confirm('TUN 会修改 NAS 路由和 DNS，可能影响远程访问。确认可以从局域网恢复访问后再开启。')
    )
      return
    perform(() => save({ action: 'tun', tun: !state.tun }))
  }
})
$('kind').onchange = $('url').oninput = sourceType
$('search').oninput = renderFlows
$('reload').onclick = () =>
  perform(async () => {
    measured.clear()
    await loadNodes()
  })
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
      many('[data-tun]', (b) => (b.disabled = true))
      setMany('[data-tun-label]', '状态未知')
      setMany('[data-tun-detail]', '请检查飞牛登录状态和内核服务')
      $('checkGrid').replaceChildren()
      text('evidence', '')
      $('health').classList.remove('good')
      $('notice').hidden = false
      text('message', e.message)
      text('hint', '请检查飞牛登录状态。页面将自动重连。')
    }
  }
  setTimeout(poll, 2000)
}
poll()
