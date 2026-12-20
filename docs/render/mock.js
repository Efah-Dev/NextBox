// A stand-in for the Go backend, used only to render the README images (see
// render.mjs). It is injected in front of the real frontend bundle and
// provides window.go.app.App and window.runtime with made-up data.
//
// URL parameters:
//   lang=en          English
//   theme=dark       dark theme
//   page=nodes|connections|logs|settings
//   skipped=1                            the example subscription's last update left nodes out
//   section=route|policy|dns|backup|…   the settings section (page=settings)
(() => {
  const q = new URLSearchParams(location.search)
  const en = q.get('lang') === 'en'
  const theme = q.get('theme') === 'dark' ? 'dark' : 'light'
  const page = q.get('page') || 'home'
  const section = q.get('section') || ''
  const tr = (zh, english) => (en ? english : zh)
  const now = Date.now()
  const sec = Math.floor(now / 1000)
  const GB = 1024 ** 3
  const MB = 1024 ** 2

  // store.DefaultSettings with a few choices made
  const settings = {
    theme, accentColor: '#F472B6', accentColor2: '#60A5FA', language: en ? 'en' : 'zh-CN',
    lightLevel: 20, darkLevel: 60, themeScale: 2, themeStyle: '', mica: false,
    listenAddress: '127.0.0.1', mixedPort: 2030, allowLan: false, systemProxy: true,
    tunEnabled: false, tunStack: 'mixed', tunStrictRoute: true, tunMtu: 9000, tunFakeIp: true, fakeIpExclude: '', tunExclude: '',
    routeMode: 'rule', blockAds: true, finalTarget: 'policy:1', routeView: 'path',
    scenes: [
      { id: 'cn', enabled: true, target: 'direct' },
      { id: 'ai', enabled: true, target: 'policy:2', only: ['claude', 'chatgpt', 'gemini'] },
      { id: 'media', enabled: true, target: 'policy:1' },
      { id: 'games', enabled: true, target: 'direct' },
    ],
    rules: [
      { kind: 'ads', values: [], target: 'block' },
      { kind: 'scene', values: ['ai'], target: '' },
      { kind: 'set', values: [], target: 'policy:3', name: tr('下载', 'Downloads'), items: [{ kind: 'suffix', values: ['github.com', 'githubusercontent.com', 'steamcontent.com'] }, { kind: 'process', values: ['IDMan.exe'] }] },
      { kind: 'scene', values: ['media'], target: '' },
      { kind: 'geosite', values: ['telegram'], target: 'proxy', name: 'Telegram' },
      { kind: 'process', values: ['Steam.exe', 'WeChat.exe'], target: 'direct' },
      { kind: 'scene', values: ['games'], target: '' },
      { kind: 'scene', values: ['cn'], target: '' },
    ],
    ruleSets: [], ruleSetMirror: 'local', bypassResolve: 'smart',
    remoteDns: 'https://1.1.1.1/dns-query', directDns: 'https://223.5.5.5/dns-query', dnsOverrides: [],
    enableIpv6: false, sniff: true,
    testUrl: 'https://www.gstatic.com/generate_204', testTimeout: 8000, testConcurrency: 16, testMode: 'url', sortAfterTest: 'none',
    trayItems: [], trayHiddenGroups: [], nodeView: 'list',
    subUserAgent: 'clash-verge/v2.4.2 NextBox (mihomo compatible)', subUpdateByProxy: false, subFetch: 'auto',
    subAutoUpdate: true, subUpdateHours: 12, autoCheckUpdate: true, updateIgnored: '',
    countrySource: 'exit', countryNoticeShown: true, ruleTipShown: true,
    logLevel: 'info', logToFile: false, logFileMaxMb: 10, logKeepDays: 7, logViewLimit: 500,
    connectOnStart: false, autoStart: true, autoStartConnect: true, closeToTray: true, findProcess: false,
  }

  // [name, type, transport, country, latency ms (-1 = timeout), download speed MB/s]
  const sub = [
    ['Hong Kong 01', 'vless', 'Reality', 'HK', 39, 48.2], ['Hong Kong 02', 'hysteria2', '', 'HK', 45, 61.7],
    ['Hong Kong 03', 'trojan', 'WS · TLS', 'HK', 52, 22.4], ['Tokyo 01', 'vless', 'Reality', 'JP', 48, 55.1],
    ['Tokyo 02', 'hysteria2', '', 'JP', 62, 72.6], ['Osaka 01', 'trojan', 'TLS', 'JP', 71, 31.9],
    ['Singapore 01', 'vless', 'WS · TLS', 'SG', 76, 26.3], ['Singapore 02', 'tuic', '', 'SG', 84, 38.0],
    ['Taipei 01', 'anytls', '', 'TW', 58, 19.5], ['Seoul 01', 'vmess', 'WS · TLS', 'KR', 95, 17.2],
    ['Los Angeles 01', 'vless', 'Reality', 'US', 148, 12.8], ['San Jose 01', 'shadowsocks', '', 'US', 156, 9.6],
    ['Frankfurt 01', 'vless', 'Reality', 'DE', 212, 6.1], ['London 01', 'trojan', 'TLS', 'GB', 231, 0],
    ['Sydney 01', 'trojan', 'TLS', 'AU', -1, 0],
  ]
  const own = [['Home relay', 'wireguard', '', 'CN', 12, 0], ['Tokyo VPS', 'vless', 'Reality', 'JP', 54, 41.0]]
  const transport = (type, t) => {
    if (t === 'Reality') return { tls: { enabled: true, reality: { enabled: true } } }
    if (t.startsWith('WS')) return { transport: { type: 'ws' }, tls: { enabled: true } }
    if (t === 'TLS') return { tls: { enabled: true } }
    return {}
  }
  const profiles = []
  const add = (groupId, list) =>
    list.forEach(([name, type, t, country, latency, speed]) => {
      const id = profiles.length + 1
      profiles.push({
        id, groupId, name, type, country, countrySource: 'server', latency, testedAt: sec - 600,
        latencyError: latency < 0 ? 'timeout' : undefined, latencyKind: 'url',
        outbound: { type, server: name.toLowerCase().replace(/\s+/g, '') + '.example.net', server_port: 443, ...transport(type, t) },
        upload: Math.round((16 - id) ** 2 * 0.011 * GB), download: Math.max(0, Math.round((16 - id) ** 2 * 0.19 * GB)),
        speed,
      })
    })
  add(1, sub)
  add(2, own)
  const byName = (n) => profiles.find((p) => p.name === n)
  const tokyo = byName('Tokyo 01')
  tokyo.unlock = [
    { service: 'netflix', status: 'yes', region: 'JP' },
    { service: 'disney', status: 'yes', region: 'JP' },
    { service: 'youtube', status: 'yes', region: 'JP' },
    { service: 'chatgpt', status: 'yes', region: 'JP' },
    { service: 'gemini', status: 'yes', region: 'JP' },
    { service: 'tiktok', status: 'partial', region: 'JP', note: tr('仅网页', 'Web only') },
  ]
  tokyo.unlockAt = sec - 1800
  tokyo.countrySource = 'exit'

  const member = (p) => ({ id: p.id, name: p.name, type: p.type, latency: p.latency, country: p.country })
  const inCountry = (c) => profiles.filter((p) => p.groupId === 1 && p.country === c).map(member)
  const policies = [
    { id: 1, name: tr('香港 · 延迟最低', 'Hong Kong · lowest latency'), match: 'country', country: 'HK', mode: 'auto', interval: 10, nodes: inCountry('HK'), now: byName('Hong Kong 01').id, rules: 2 },
    { id: 2, name: tr('日本 · AI', 'Japan · AI'), match: 'country', country: 'JP', mode: 'auto', interval: 10, pinned: tokyo.id, nodes: inCountry('JP'), now: tokyo.id, rules: 1 },
    { id: 3, name: tr('下载最快', 'Fastest download'), match: 'manual', members: profiles.filter((p) => p.groupId === 1 && p.latency > 0).slice(0, 9).map((p) => p.id), mode: 'speed', schedule: 'daily', times: ['08:00', '21:00'], speedTop: 5, selected: byName('Tokyo 02').id, nodes: profiles.filter((p) => p.groupId === 1 && p.latency > 0).slice(0, 9).map(member), now: byName('Tokyo 02').id, rules: 1 },
    { id: 4, name: tr('美国 · 按顺序', 'US · in order'), match: 'country', country: 'US', mode: 'fallback', interval: 10, nodes: inCountry('US'), now: byName('Los Angeles 01').id, rules: 0 },
  ]

  const state = {
    // ?off=1 shows the app disconnected, ?policy=<id> with that policy group in use
    version: '2.7.3', running: !q.get('off'), runningId: tokyo.id, selectedId: tokyo.id, selectedPolicy: Number(q.get('policy') || 0), currentGroupId: 1,
    startedAt: now - (42 * 60 + 18) * 1000, testing: false, proxyMode: 'system', elevated: false, serviceReady: true,
    coreFound: true, corePath: 'core\\sing-box.exe', dataDir: 'config', settings, locked: false, encryption: 'windows', micaSupported: true,
    groups: [
      {
        id: 1, name: tr('示例订阅', 'Example'), url: 'https://example.com/sub', updatedAt: sec - 3 * 3600, usageAt: sec - 3 * 3600,
        usage: { upload: 3.2 * GB, download: 41.5 * GB, total: 200 * GB, expire: sec + 86 * 86400 },
        // skipped=1: the last update left nodes out (the mark on the row, the list behind it)
        ...(q.get('skipped') ? { skipped: {
          count: 7,
          reasons: [
            { reason: tr('XHTTP 是 Xray 专有的传输方式，sing-box 内核不支持，请在服务端改用 TCP / WS / gRPC / HTTPUpgrade', 'XHTTP is a transport of Xray only; sing-box does not support it'), count: 4 },
            { reason: tr('VLESS 加密（encryption=mlkem768x25519plus）是 Xray 专有功能，sing-box 内核不支持', 'VLESS encryption is an Xray-only feature that sing-box does not support'), count: 2 },
            { reason: tr('不支持的 ss 插件 xray-plugin', 'Unsupported ss plugin xray-plugin'), count: 1 },
          ],
          items: [
            { name: 'HK 01 XHTTP', reason: tr('XHTTP 是 Xray 专有的传输方式，sing-box 内核不支持，请在服务端改用 TCP / WS / gRPC / HTTPUpgrade', 'XHTTP is a transport of Xray only') },
            { name: 'HK 02 XHTTP', reason: tr('XHTTP 是 Xray 专有的传输方式，sing-box 内核不支持，请在服务端改用 TCP / WS / gRPC / HTTPUpgrade', 'XHTTP is a transport of Xray only') },
            { name: 'JP 01', reason: tr('VLESS 加密（encryption=mlkem768x25519plus）是 Xray 专有功能，sing-box 内核不支持', 'VLESS encryption is an Xray-only feature') },
            { name: 'US 03 SS', reason: tr('不支持的 ss 插件 xray-plugin', 'Unsupported ss plugin xray-plugin') },
          ],
        } } : {}),
      },
      { id: 2, name: tr('自建节点', 'My servers'), url: '' },
    ],
  }

  const logs = [
    '21:30:02 [GUI] ' + tr('已加载内置规则集: ', 'Loaded built-in rule-set: ') + 'geoip-cn',
    '21:30:02 [GUI] ' + tr('已加载内置规则集: ', 'Loaded built-in rule-set: ') + 'geosite-cn',
    '21:30:05 [GUI] ' + tr('正在连接: ', 'Connecting: ') + 'Tokyo 01',
    '21:30:05 INFO inbound/mixed[mixed-in]: tcp server started at 127.0.0.1:2030',
    '21:30:05 INFO sing-box started (0.12s)',
    '21:30:05 [GUI] ' + tr('内核已启动，混合代理端口 ', 'Core started, mixed proxy port ') + '2030',
    '21:30:11 INFO outbound/vless[Tokyo 01]: outbound connection to www.example.com:443',
    '21:30:12 INFO outbound/direct[direct]: outbound connection to www.example.cn:443',
  ]

  // what each connection matched and where it left (the connections page and 分流去向)
  const kinds = [
    ['api.example-ai.com', 'chrome.exe', { source: 'scene', scene: 'ai' }, ['Tokyo 01', tr('日本 · AI', 'Japan · AI'), 'nb-step:scene:ai'], 60],
    ['video.example.net', 'msedge.exe', { source: 'scene', scene: 'media' }, ['Hong Kong 01', tr('香港 · 延迟最低', 'Hong Kong · lowest latency'), 'nb-step:scene:media'], 140],
    ['www.example.cn', 'msedge.exe', { source: 'scene', scene: 'cn' }, ['direct', 'nb-step:scene:cn'], 70],
    ['objects.githubusercontent.com', 'chrome.exe', { source: 'rule', kind: 'set', name: tr('下载', 'Downloads') }, ['Tokyo 02', tr('下载最快', 'Fastest download'), 'nb-step:rule:2'], 110],
    ['192.168.1.20', 'explorer.exe', { source: 'private' }, ['direct'], 4],
    ['cdn.example-game.com', 'Steam.exe', { source: 'rule', kind: 'process', values: ['Steam.exe'] }, ['direct', 'nb-step:rule:5'], 50],
    ['web.telegram.org', 'Telegram.exe', { source: 'rule', kind: 'geosite', name: 'Telegram' }, ['Tokyo 01', 'nb-step:rule:4'], 6],
    ['www.example.com', 'chrome.exe', { source: 'final' }, ['Hong Kong 01', tr('香港 · 延迟最低', 'Hong Kong · lowest latency'), 'proxy'], 20],
  ]
  const connection = (i) => {
    const [host, proc, match, chains, weight] = kinds[i % kinds.length]
    const ip = /^[\d.]+$/.test(host)
    return {
      id: String(i), upload: 900 * weight * (1 + (i % 3)), download: Math.round(weight * 64000 * (1.6 - i / 30)), start: new Date(now - i * 9000).toISOString(),
      chains, rule: '', match,
      metadata: {
        network: i % 7 === 4 ? 'udp' : 'tcp', type: 'mixed', sourceIP: '127.0.0.1', sourcePort: String(50000 + i),
        destinationIP: ip ? host : '', destinationPort: ip ? '445' : '443', host: ip ? '' : host,
        processPath: 'C:\\Program Files\\App\\' + proc,
      },
    }
  }

  const services = [['netflix', 'Netflix'], ['disney', 'Disney+'], ['youtube', 'YouTube Premium'], ['chatgpt', 'ChatGPT'], ['gemini', 'Gemini'], ['tiktok', 'TikTok']]
  const app = {
    GetState: () => state,
    GetProfiles: (groupId) => (groupId ? profiles.filter((p) => p.groupId === groupId) : profiles),
    GetProfile: (id) => profiles.find((p) => p.id === id),
    GetSpeeds: () => profiles.filter((p) => p.speed).map((p) => ({ id: p.id, speed: p.speed * MB, bytes: 50 * MB, at: sec - 900 })),
    GetPolicies: () => policies,
    GetLogs: () => ({ lines: logs, next: logs.length }),
    GetConnections: () => ({
      downloadTotal: 1.86 * GB, uploadTotal: 0.092 * GB, memory: 38 << 20,
      connections: Array.from({ length: 23 }, (_, i) => connection(i)),
    }),
    GetCoreInfo: () => ({
      found: true, version: '1.14.9', channel: 'stable', environment: 'go1.27.3 windows/amd64',
      tags: 'with_gvisor,with_quic,with_utls,with_naive_outbound,with_wireguard,with_clash_api', revision: '', cgo: 'disabled',
    }),
    GetLogFilesInfo: () => ({ count: 0, bytes: 0, dir: 'config\\logs' }),
    GetExitInfo: () => ({ nodeId: tokyo.id, checking: false, ip: '103.151.12.21', country: 'JP', asn: 906, org: 'DMIT Cloud Services', latency: 48, at: now }),
    UnlockServices: () => services.map(([id, name]) => ({ id, name })),
    AdBlockSources: () => [{ id: '', name: tr('内置规则', 'Built-in'), url: '', note: '' }],
    GetUpdateState: () => ({ phase: '', version: '', done: 0, total: 0 }),
    CheckUpdate: () => ({ app: { current: '2.7.1', latest: '2.7.1', hasUpdate: false }, core: { current: '1.14.9', latest: '1.14.9', hasUpdate: false } }),
    TakeUpdated: () => null,
    GetServiceInfo: () => ({ installed: true, running: true, version: '2.7.1' }),
    GetAutoStartStatus: () => ({ enabled: true, ok: true }),
    NetworkInterfaces: () => [],
    ListAdapters: () => [],
    LocalBackups: () => [0, 1, 2].map((i) => ({ name: `auto-2026-12-${17 - i}.json`, time: sec - i * 86400, size: 48213 + i * 300 })),
    GetWebDAV: () => ({ url: 'https://dav.example.com/dav/', user: 'nextbox', password: 'x', dir: 'NextBox', auto: 'change', backupPassword: '' }),
    GetWebDAVState: () => ({ last: sec - 3600, hash: '', error: '' }),
    DNSPath: () => [],
    DNSOverrideHits: () => [],
    ChainsUsing: () => [],
    // skipped=1: updating the example subscription leaves nodes out again
    UpdateSubscription: () => {
      const sub = state.groups[0]
      if (!sub.skipped) return tr('“示例订阅”更新完成：23 个节点', '"Example" updated: 23 nodes')
      emit('import-skipped', sub.skipped)
      return tr('“示例订阅”更新完成：23 个节点，7 个未导入', '"Example" updated: 23 nodes, 7 not imported')
    },
  }
  const listeners = {}
  const emit = (name, data) => (listeners[name] ?? []).forEach((cb) => cb(data))
  // every other call succeeds and does nothing
  const handler = { get: (target, name) => (...args) => Promise.resolve(target[name]?.(...args)) }
  window.go = { app: { App: new Proxy(app, handler) } }

  window.runtime = {
    EventsOn(name, cb) {
      ;(listeners[name] ??= []).push(cb)
      if (name === 'navigate' && page !== 'home') setTimeout(() => emit('navigate', page), 50)
      return () => {}
    },
    WindowIsMaximised: () => Promise.resolve(false),
    WindowMinimise() {},
    WindowToggleMaximise() {},
    WindowSetDarkTheme() {},
    WindowSetLightTheme() {},
    OnFileDrop() {},
    ClipboardGetText: () => Promise.resolve(''),
    ClipboardSetText: () => Promise.resolve(true),
  }

  // section=: a settings section, or the policy groups of the nodes page,
  // opened by clicking its entry in the side panel
  if (section) {
    const labels = {
      route: ['分流规则', 'Routing rules'], policy: ['分组代理', 'Policy groups'], dns: ['DNS', 'DNS'],
      backup: ['数据与备份', 'Data & backup'], appearance: ['外观', 'Appearance'],
    }
    const want = labels[section] ? tr(...labels[section]) : section
    // the last match: a heading of the same name comes before the entry
    let clicks = 0
    const timer = setInterval(() => {
      const hit = [...document.querySelectorAll('.side *')].filter((el) => el.childElementCount < 4 && el.textContent.trim().replace(/\s*\d+$/, '') === want).pop()
      if (hit) hit.click()
      if (hit && ++clicks === 3) clearInterval(timer)
    }, 400)
  }

  // one minute of traffic for the speed chart, replayed quickly
  let tick = 0
  const timer = setInterval(() => {
    if (!listeners.traffic) return
    const wave = 0.58 + 0.27 * Math.sin(tick / 6.5) + 0.12 * Math.sin(tick / 1.9 + 1)
    emit('traffic', { up: Math.round(182e3 * (0.7 + 0.5 * wave)), down: Math.round(8.6e6 * wave) })
    if (++tick >= 60) clearInterval(timer)
  }, 15)
})()
