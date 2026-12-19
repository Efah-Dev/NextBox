import { t } from './i18n'
// Thin typed wrapper over the Wails bindings (window.go.app.App, the App of
// internal/app) and runtime.
// Using window.* directly keeps the frontend independent of generated files.

/** DNS 复写: domains answered by a DNS server of their own, or with fixed addresses. */
export interface DnsOverride {
  domains: string[] // suffixes with server, full names with ips
  server?: string
  viaProxy?: boolean
  ips?: string[]
  disabled?: boolean
}

export type TestMode = 'tcp' | 'url'

export interface Settings {
  theme: 'auto' | 'light' | 'dark'
  accentColor: string
  language: string
  /** how far the light theme is dimmed, 0-100 (20 = classic, 0 = white) */
  lightLevel: number
  /** how deep the dark theme goes, 0-100 (60 = classic, 100 = black) */
  darkLevel: number
  themeScale: number
  recentColors?: string[]
  listenAddress: string
  mixedPort: number
  allowLan: boolean
  systemProxy: boolean
  tunEnabled: boolean
  tunStack: string
  tunStrictRoute: boolean
  tunMtu: number
  tunFakeIp: boolean
  fakeIpExclude: string
  /** IP ranges kept out of TUN, one per line */
  tunExclude: string
  routeMode: 'rule' | 'global' | 'direct'
  blockAds: boolean
  /** Where the last step ("everything else") sends traffic in rule mode: "" = the selected node. */
  finalTarget?: string
  rules: Rule[]
  scenes: Scene[]
  ruleSetMirror: string
  /** look of the routing rules page */
  routeView?: RouteView
  /** hide the steps that are switched off (scenes, ad blocking) */
  routeHideOff?: boolean
  /** DNS that resolves names for the IP steps ("bypass mainland China"): remote (default) | direct */
  /** how "bypass mainland China" resolves names: smart (default), remote or direct */
  bypassResolve?: string
  remoteDns: string
  directDns: string
  dnsOverrides?: DnsOverride[]
  enableIpv6: boolean
  sniff: boolean
  testUrl: string
  testTimeout: number
  testConcurrency: number
  testMode: TestMode // UDP protocols and chain proxies are always tested by URL
  sortAfterTest: '' | 'default' | 'latency' | 'none' // after a speed test of a group: not chosen yet (asked once), the subscription's order, by latency, as it is
  /** download speed test: the file, and seconds / MB at most per node (0 = defaults) */
  speedTestUrl?: string
  speedTestSeconds?: number
  speedTestMb?: number
  /** system-wide hotkeys by action ("Ctrl+Alt+P") */
  hotkeys?: Record<string, string>
  /** the parts of the tray menu that are shown (none = all) */
  trayItems?: string[]
  /** how the node page lists nodes */
  nodeView?: 'list' | 'grid'
  /** 'duo': two theme colours, accentColor and accentColor2 */
  themeStyle?: '' | 'duo'
  accentColor2?: string
  /** the desktop shows through the window (Windows 11, see AppState.micaSupported) */
  mica?: boolean
  /** the background picture: a copy in the data folder (see PickBackground), "" = none */
  background?: string
  /** how solid the cards over it are, in percent (0 = 78) */
  backgroundOpacity?: number
  /** how much the picture is blurred: "" a little, "none", "strong" */
  backgroundBlur?: string
  /** turns off the daily backup on this computer */
  noLocalBackup?: boolean
  subUserAgent: string
  subUpdateByProxy: boolean
  /** '' auto (proxy while connected, then direct), 'direct' or 'proxy' */
  subFetch?: string
  subAutoUpdate: boolean
  subUpdateHours: number
  autoCheckUpdate: boolean
  /** the ad-blocking list: "" built-in, or an ID of AdBlockSources */
  adBlockSource?: string
  /** the groups left out of the tray menu, and its node list folded */
  trayHiddenGroups?: number[] | null
  trayNodesFolded?: boolean
  /** "" checks once a day and asks before downloading; "off" does not check */
  updateMode?: string
  /** a version the user skipped */
  updateIgnored?: string
  /** what a node's country is judged by: the exit IP or the server IP */
  countrySource: 'exit' | 'server'
  countryNoticeShown: boolean
  ruleTipShown: boolean
  logLevel: string
  logToFile: boolean
  logFileMaxMb: number
  logKeepDays: number
  logViewLimit: number
  connectOnStart: boolean
  autoStart: boolean
  autoStartConnect: boolean
  closeToTray: boolean
  findProcess: boolean
}

export type RuleKind = 'geosite' | 'suffix' | 'domain' | 'keyword' | 'regex' | 'geoip' | 'cidr' | 'process' | 'package' | 'port' | 'network' | 'srcip'
/** what an item of a rule set can be: any rule kind, or a sing-box rule-set at an address */
export type ItemKind = RuleKind | 'url'
/** places of ad blocking and of a scene among the rules (values[0] = scene id) */
export type StepKind = 'ads' | 'scene'

/** 'proxy' | 'direct' | 'block' | 'policy:<id>' */
export type Target = string

/** Looks of the routing rules page: the service catalog, the cards of v2.0, the route. */
export type RouteView = 'path' | 'cards'

export interface Rule {
  kind: RuleKind | StepKind | 'set'
  values: string[]
  target: Target
  disabled?: boolean
  app?: string // the service of the catalog it was set from
  /** what the user calls it (shown on the connections page); every rule set has one */
  name?: string
  /** a rule set's contents (kind 'set') */
  items?: RuleItem[]
}

export interface RuleItem {
  kind: ItemKind
  values: string[]
}

export interface Scene {
  id: string
  enabled: boolean
  target: Target
  /** only these services of the scene (sceneServices); none = the whole category */
  only?: string[]
}

export interface Policy {
  id: number
  name: string
  match: 'country' | 'keyword' | 'manual'
  country?: string
  keyword?: string
  members?: number[]
  groupId?: number
  /** auto: the lowest latency; speed: the fastest download (NextBox picks it); select: the user's pick */
  mode: 'auto' | 'speed' | 'fallback' | 'select'
  selected?: number
  /** the member the user fixed in an automatic group (0 = none): kept while the tests go on */
  pinned?: number
  /** minutes between the tests of an automatic group (0 = 10; a speed group at least 30) */
  interval?: number
  /** '' tests every interval; 'daily' at times ("HH:MM") */
  schedule?: '' | 'daily'
  times?: string[]
  /** how many members a speed group tests the download of (0 = 5) */
  speedTop?: number
}

/** One step of the DNS query path (设置 → DNS, config.DNSStep): what it
 * matches, in the order the core goes through them, and which server answers. */
export interface DNSStep {
  kind: 'hosts' | 'override' | 'entry' | 'fakeip-exclude' | 'smart' | 'fakeip' | 'final' | 'node'
  source?: 'ads' | 'rule' | 'scene' // kind "entry"
  index: number // kind "entry", source "rule": its place in the rules
  scene?: string
  values?: string[] // the domains of hosts, override, fakeip-exclude
  server: 'direct' | 'remote' | 'fakeip' | 'block' | 'hosts' | 'override' | 'smart'
  addr?: string
  proxy?: boolean
  sub?: boolean // the subscription's own DNS
  otherTypes?: boolean // final with FakeIP: only the queries not for an address
}

export interface PolicyMember {
  id: number
  name: string
  type: string
  latency: number
  country: string
}

export interface PolicyView extends Policy {
  nodes: PolicyMember[]
  /** the member the running core uses (0 = not running / unused) */
  now: number
  rules: number
}

export interface RouteMatch {
  input: string
  source: 'excluded' | 'private' | 'ads' | 'rule' | 'scene' | 'final'
  /** the step in settings.rules, -1 when it has none */
  index: number
  scene: string
  target: Target | 'final'
  note?: string
  /** the address a domain was resolved to before the IP steps */
  resolved?: string
}

/** A node that is kept and the copies of it (same connection, other names) that go. */
export interface DupSet {
  keep: Profile
  drop: Profile[]
  running?: boolean
}

export interface ExitInfo {
  nodeId: number
  checking: boolean
  ip: string
  country: string
  asn?: number // the network of ip, looked up after it
  org?: string
  latency: number
  error?: string
  failed?: 'test' | 'trace' // the request that failed: no test URL answered (the node is down), or where it leaves
  testError?: string // the test URL failed but the fallback answered: the node works, the test URL does not
  at: number
}

export interface AutoStartStatus {
  enabled: boolean
  ok: boolean
  method: '' | 'run' | 'task' | 'service'
  problem: '' | 'missing' | 'moved' | 'disabled' | 'tun' | 'user' | 'error'
  detail?: string
  /** the program sits where Windows may not find it at the next start */
  location?: '' | 'temp' | 'removable'
  records: AutoStartRecord[]
}

export interface AutoStartRecord {
  at: number
  result: 'connected' | 'failed' | 'locked' | 'noNode' | 'started' | 'missed'
  detail?: string
}

export interface Adapter {
  name: string
  networks: string[]
}

export interface BackupOptions {
  nodes: boolean
  rules: boolean
  appearance: boolean
  settings: boolean
  password: string
  replace?: boolean
}

export interface BackupInfo {
  encrypted: boolean
  needPassword: boolean
  platform: string
  version: number
  hasNodes: boolean
  hasRules: boolean
  hasSettings: boolean
  hasAppearance: boolean
  summary: { groups: number; subscriptions: number; nodes: number; chains: number; policies: number; /** nodes this version cannot use: left out by the import */ unsupported?: number }
  rules: number
  /** rules by Android app, kept but only used by NextBox for Android */
  androidRules: number
}

export interface SubscriptionInfo {
  upload: number
  download: number
  total: number
  expire: number
}

/** What a group's nodes can be sorted by, and which way ("" = the normal order). */
export type SortKey = 'name' | 'type' | 'latency' | 'region' | 'speed'
export type SortDir = '' | 'asc' | 'desc'

export interface Group {
  id: number
  name: string
  url: string
  userAgent?: string
  updatedAt?: number
  usage?: SubscriptionInfo
  /** when usage came (unix seconds); older than updatedAt when the last update had none */
  usageAt?: number
  default?: boolean
  /** the nodes of this subscription were reordered by hand */
  manualOrder?: boolean
  /** how the nodes are sorted (store.SortGroup); sortDir "" is the normal order */
  sortBy?: SortKey
  sortDir?: SortDir
  /** the parts of a Clash subscription taken over on updates; unset until asked */
  clash?: ClashImport
  /** what the last update left out and why */
  skipped?: import('./skipped').SkipSummary
  /** the subscription's own DNS (订阅专属 DNS) */
  dns?: GroupDNS
  /** the DNS the subscription names, as of its last update */
  suggestedDns?: GroupDNS
  // the user turned the suggested DNS off
  noSubDns?: boolean
}

export interface GroupDNS {
  remote?: string
  resolver?: string
}

/** The nodes a DNS override looks up the server name of (DNSOverrideHits). */
export interface OverrideHits {
  count: number
  names: string[] | null
}

export interface ClashImport {
  groups: boolean
  rules: boolean
  dns: boolean
  /** the server the subscription names for its nodes' names */
  subDns: boolean
  /** its other server, as the remote DNS while connected to it */
  subRemote?: boolean
}

/** What the Clash parts of a subscription would make (the dialog that asks). */
export interface ClashInfo {
  nodes: number
  preview: { groups: string[] | null; rules: number; ruleTotal: number; sets: number; dns: number; skipped: string[] | null; subDns: GroupDNS | null }
  current: ClashImport | null
}

export type Outbound = Record<string, any>

/** What one service said in an unlock check. */
export interface UnlockResult {
  service: string
  status: 'yes' | 'partial' | 'no' | 'failed'
  region?: string
  note?: string
}

/** A daily backup on this computer. */
export interface LocalBackup {
  name: string
  time: number
  size: number
}

/** Where WebDAV backups go (webdav.Config). auto: '' off, 'change', 'daily'. */
export interface WebDAVConfig {
  url: string
  user: string
  password: string
  dir: string
  auto?: '' | 'change' | 'daily'
  backupPassword?: string
}

export interface WebDAVState {
  last: number
  hash: string
  error: string
}

export interface WebDAVFile {
  name: string
  size: number
  modified: string
  device: string
}

/** A device sharing on the network (lanshare.Meta). */
export interface ShareMeta {
  id: string
  device: string
  platform: string
  port: number
  secret: boolean
  host: string
  addrs?: string[]
  /** 'share': it shares (take it); 'receive': it waits for one (send to it) */
  mode?: string
  summary: { groups: number; nodes: number; policies: number; rules: number; settings: boolean }
}

/** A network adapter of this computer (config.Interface). */
export interface NetInterface {
  name: string
  addrs: string[]
}

export interface Profile {
  id: number
  groupId: number
  name: string
  type: string
  outbound: Outbound
  /** the network adapter it dials through; '' = the default one */
  interface?: string
  latency: number
  latencyError?: string
  /** how the latency was measured */
  latencyKind?: TestMode
  testedAt?: number
  upload: number
  download: number
  /** member IDs of a chain proxy (type 'chain'), entry first */
  chain?: number[]
  /** the members, resolved by the backend (they may live in other groups) */
  members?: ChainHop[]
  country?: string
  countryIp?: string
  countrySource?: 'exit' | 'server'
  countryAt?: number
  /** an information entry of the subscription ("剩余流量…"), not a node */
  info?: boolean
  /** the last unlock check */
  unlock?: UnlockResult[] | null
  unlockAt?: number
}

export interface ChainHop {
  id: number
  name: string
  type: string
  groupId: number
  country?: string
  countrySource?: string
  /** deleted, or renamed by a subscription update */
  missing?: boolean
}

export interface ChainInput {
  id: number
  /** -1 creates a new group for it */
  groupId: number
  name: string
  chain: number[]
  /** result of a test of exactly these hops in the editor, kept on save (0 = none) */
  latency?: number
  exit?: { ip: string; country: string }
}

export interface AppState {
  version: string
  running: boolean
  runningId: number
  selectedId: number
  /** the policy group the connection uses instead of the node (0 = the node) */
  selectedPolicy: number
  currentGroupId: number
  startedAt: number
  testing: boolean
  proxyMode: '' | 'system' | 'tun'
  elevated: boolean
  /** the NextBox service can run TUN mode */
  serviceReady: boolean
  coreFound: boolean
  corePath: string
  dataDir: string
  settings: Settings
  groups: Group[]
  /** the node list waits for its start-up password */
  locked: boolean
  encryption: '' | 'windows' | 'password'
  /** Windows draws Mica behind the window (Settings.mica) */
  micaSupported?: boolean
}

export interface Connection {
  id: string
  metadata: {
    network: string
    type: string
    sourceIP: string
    destinationIP: string
    sourcePort: string
    destinationPort: string
    host: string
    processPath: string
  }
  upload: number
  download: number
  start: string
  chains: string[]
  rule: string
  match?: ConnMatch
}

/** The routing step a connection took. */
export interface ConnMatch {
  source: 'rule' | 'scene' | 'private' | 'excluded' | 'dns' | 'final' | 'other'
  scene?: string
  name?: string
  app?: string
  kind?: string
  values?: string[]
  count?: number
}

export interface ServiceInfo {
  installed: boolean
  running: boolean
  usable: boolean
  dir: string
  version?: string
  problem?: '' | 'stopped' | 'notAllowed' | 'outdated' | 'error'
  detail?: string
  canInstall: boolean
}

export interface RunningProgram {
  name: string
  path: string
}

export interface Connections {
  downloadTotal: number
  uploadTotal: number
  memory: number
  connections: Connection[]
}

export interface CoreInfo {
  found: boolean
  version: string
  channel: 'stable' | 'testing' | ''
  environment: string
  tags: string
  revision: string
  cgo: string
}

/** An installed version next to the latest release (latest is '' when unknown). */
export interface UpdateItem {
  current: string
  latest: string
  url: string
  hasUpdate: boolean
  /** another major version: not installed from here, the user gets the release page */
  manual?: boolean
  /** the release notes (Markdown) */
  notes?: string
}

/** Where an update of NextBox stands (DownloadUpdate). */
export interface UpdateState {
  phase: '' | 'downloading' | 'ready' | 'error'
  version?: string
  done?: number
  total?: number
  viaProxy?: boolean
  error?: string
}

/** The first start after an update. */
export interface Updated {
  from: string
  to: string
  notes?: string
  failed?: boolean
}

export interface UpdateInfo {
  app: UpdateItem
  core: UpdateItem
}

/** Consecutive log lines; next = lines logged so far, up to the last one. */
export interface LogBatch {
  lines: string[]
  next: number
}

export interface LatencyResult {
  id: number
  latency: number
  error?: string
  /** not measurable this way (a chain proxy in a TCP test); the old result stands */
  skipped?: boolean
  /** where the node's traffic leaves, when it was looked up */
  exit?: { ip: string; country: string }
  /** how it was measured */
  kind?: TestMode
}

/** A download speed test result (core.SpeedResult). */
export interface SpeedResult {
  id: number
  speed: number // bytes per second
  bytes: number
  error?: string
  /** when it was measured (unix seconds) */
  at?: number
}

/** What pasted or dropped text holds (link.Classify). */
export interface Classified {
  kind: 'subscription' | 'nodes' | 'none'
  url?: string
  name?: string
  named?: boolean
  count?: number
  likelyProxy?: boolean
}

export interface SubscriptionAdd {
  message?: string
  needName?: boolean
  suggest?: string
}

/** What a dropped file is (InspectFile). */
export interface DroppedFile {
  kind: 'backup' | 'config' | 'subscription' | 'nodes' | 'none'
  path: string
  name: string
  link: Classified
  count?: number
}

const w = window as any

function call<T>(name: string, ...args: unknown[]): Promise<T> {
  const app = w.go?.app?.App
  if (!app) return Promise.reject(new Error(t('后端未就绪：请使用 wails dev / wails build 运行')))
  return app[name](...args).catch((e: unknown) => {
    throw new Error(typeof e === 'string' ? e : (e as any)?.message ?? String(e))
  })
}

export const api = {
  getState: () => call<AppState>('GetState'),
  /** the first screen is drawn: the window may show */
  uiReady: () => call<void>('UIReady'),
  connect: () => call<void>('Connect'),
  disconnect: () => call<void>('Disconnect'),
  saveSettings: (s: Settings) => call<void>('SaveSettings', s),

  setCurrentGroup: (id: number) => call<void>('SetCurrentGroup', id),
  addGroup: (name: string) => call<Group>('AddGroup', name),
  addSubscription: (name: string, url: string) => call<string>('AddSubscription', name, url),
  editGroup: (g: Group) => call<void>('EditGroup', g),
  deleteGroup: (id: number) => call<void>('DeleteGroup', id),
  updateSubscription: (id: number) => call<string>('UpdateSubscription', id),
  clashPreview: (id: number, fetch = false) => call<ClashInfo | null>('ClashPreview', id, fetch),
  applyClash: (id: number, opt: ClashImport) => call<string>('ApplyClash', id, opt),
  setGroupDNS: (id: number, remote: string, resolver: string) => call<void>('SetGroupDNS', id, remote, resolver),
  useSubscriptionDNS: (id: number, on: boolean) => call<void>('UseSubscriptionDNS', id, on),
  dnsOverrideHits: (list: DnsOverride[]) => call<OverrideHits[]>('DNSOverrideHits', list),
  updateAllSubscriptions: () => call<string>('UpdateAllSubscriptions'),

  getProfiles: (groupId: number) => call<Profile[]>('GetProfiles', groupId),
  getProfile: (id: number) => call<Profile>('GetProfile', id),
  importText: (text: string, groupId: number) => call<string>('ImportText', text, groupId),
  classifyText: (text: string) => call<Classified>('ClassifyText', text),
  addSubscriptionAuto: (url: string, name: string) => call<SubscriptionAdd>('AddSubscriptionAuto', url, name),
  inspectFile: (path: string) => call<DroppedFile>('InspectFile', path),
  importConfigFile: (path: string) => call<string>('ImportConfigFile', path),
  importLinksFile: (path: string, groupId: number) => call<string>('ImportLinksFile', path, groupId),
  testHotkey: (combo: string) => call<void>('TestHotkey', combo),
  saveProfile: (p: Profile) => call<Profile>('SaveProfile', p),
  networkInterfaces: () => call<NetInterface[]>('NetworkInterfaces'),
  setNodesInterface: (ids: number[], nic: string) => call<void>('SetNodesInterface', ids, nic),
  deleteProfiles: (ids: number[]) => call<void>('DeleteProfiles', ids),
  findDuplicates: () => call<DupSet[] | null>('FindDuplicates'),
  deleteDuplicates: () => call<number>('DeleteDuplicates'),
  sortGroup: (groupId: number, by: SortKey | '', dir: SortDir) => call<void>('SortGroup', groupId, by, dir),
  reorderProfiles: (groupId: number, ids: number[]) => call<void>('ReorderProfiles', groupId, ids),
  saveChain: (c: ChainInput) => call<Profile>('SaveChain', c),
  chainsUsing: (ids: number[]) => call<string[]>('ChainsUsing', ids),
  testChain: (ids: number[]) => call<LatencyResult>('TestChain', ids),
  exportLinks: (ids: number[]) => call<string>('ExportLinks', ids),
  selectProfile: (id: number) => call<void>('SelectProfile', id),

  /** sortBy: how the groups are sorted afterwards ('' keeps them as they are) */
  testLatency: (ids: number[], mode: TestMode, sortBy = '') => call<void>('TestLatency', ids, mode, sortBy),
  stopTest: () => call<void>('StopTest'),
  testSpeed: (ids: number[]) => call<void>('TestSpeed', ids),
  getSpeeds: () => call<SpeedResult[]>('GetSpeeds'),
  /** forgets the latency and / or speed results of nodes; how many had one */
  clearResults: (ids: number[], latency: boolean, speed: boolean) => call<number>('ClearResults', ids, latency, speed),
  usePolicy: (id: number) => call<void>('UsePolicy', id),

  getConnections: () => call<Connections>('GetConnections'),
  closeConnection: (id: string) => call<void>('CloseConnection', id),
  getLogs: () => call<LogBatch>('GetLogs'),
  clearLogs: () => call<void>('ClearLogs'),
  getLogFilesInfo: () => call<{ count: number; bytes: number; dir: string }>('GetLogFilesInfo'),
  clearLogFiles: () => call<number>('ClearLogFiles'),
  openLogDir: () => call<void>('OpenLogDir'),
  getCoreInfo: () => call<CoreInfo>('GetCoreInfo'),
  checkUpdate: () => call<UpdateInfo>('CheckUpdate'),
  checkUnlock: (ids: number[]) => call<void>('CheckUnlock', ids),
  unlockServices: () => call<{ id: string; name: string }[]>('UnlockServices'),
  addWarp: () => call<Profile>('AddWarp'),
  adBlockSources: () => call<{ id: string; name: string; url: string; note: string }[]>('AdBlockSources'),
  downloadUpdate: () => call<void>('DownloadUpdate'),
  cancelUpdate: () => call<void>('CancelUpdate'),
  applyUpdate: () => call<void>('ApplyUpdate'),
  getUpdateState: () => call<UpdateState>('GetUpdateState'),
  takeUpdated: () => call<Updated | null>('TakeUpdated'),

  updateRuleSets: () => call<string>('UpdateRuleSets'),
  testRoute: (input: string) => call<RouteMatch>('TestRoute', input),
  dnsPath: (s: Settings) => call<DNSStep[]>('DNSPath', s),
  rootDomain: (host: string) => call<string>('RootDomain', host),
  checkRuleSetURL: (url: string) => call<void>('CheckRuleSetURL', url),
  runningPrograms: () => call<RunningProgram[]>('RunningPrograms'),
  pickProgram: () => call<string>('PickProgram'),
  pickBackground: () => call<string>('PickBackground'),
  clearBackground: () => call<void>('ClearBackground'),
  getServiceInfo: () => call<ServiceInfo>('GetServiceInfo'),
  installService: () => call<ServiceInfo>('InstallService'),
  uninstallService: () => call<ServiceInfo>('UninstallService'),
  checkCIDRs: (text: string) => call<number[]>('CheckCIDRs', text),
  listAdapters: () => call<Adapter[]>('ListAdapters'),
  getPolicies: () => call<PolicyView[]>('GetPolicies'),
  savePolicy: (p: Policy) => call<Policy>('SavePolicy', p),
  deletePolicy: (id: number) => call<void>('DeletePolicy', id),
  selectPolicyNode: (id: number, node: number) => call<void>('SelectPolicyNode', id, node),
  /** fixes a member of an automatic group; 0 lets go */
  pinPolicyNode: (id: number, node: number) => call<void>('PinPolicyNode', id, node),

  getExitInfo: () => call<ExitInfo>('GetExitInfo'),
  refreshExit: () => call<void>('RefreshExit'),
  getAutoStartStatus: () => call<AutoStartStatus>('GetAutoStartStatus'),
  repairAutoStart: () => call<AutoStartStatus>('RepairAutoStart'),

  exportBackup: (o: BackupOptions) => call<string>('ExportBackup', o),
  chooseBackup: () => call<string>('ChooseBackup'),
  inspectBackup: (path: string, password: string) => call<BackupInfo>('InspectBackup', path, password),
  importBackup: (path: string, o: BackupOptions) => call<string>('ImportBackup', path, o),
  localBackups: () => call<LocalBackup[]>('LocalBackups'),
  openLocalBackup: (name: string) => call<string>('OpenLocalBackup', name),
  openLocalBackupDir: () => call<void>('OpenLocalBackupDir'),
  getWebDAV: () => call<WebDAVConfig>('GetWebDAV'),
  saveWebDAV: (c: WebDAVConfig) => call<void>('SaveWebDAV', c),
  testWebDAV: (c: WebDAVConfig) => call<void>('TestWebDAV', c),
  getWebDAVState: () => call<WebDAVState>('GetWebDAVState'),
  webDAVBackupNow: () => call<string>('WebDAVBackupNow'),
  webDAVList: () => call<WebDAVFile[]>('WebDAVList'),
  webDAVRestore: (name: string) => call<{ path: string; password: string }>('WebDAVRestore', name),
  sendToPhone: (host: string, hosts: string[], code: string, all: boolean) => call<string>('SendToPhone', host, hosts, code, all),
  reorderGroups: (ids: number[]) => call<void>('ReorderGroups', ids),
  deadNodes: (groupId: number) => call<{ count: number; names: string[]; untested: number }>('DeadNodes', groupId),
  deleteDeadNodes: (groupId: number, exclude: boolean) => call<number>('DeleteDeadNodes', groupId, exclude),
  deleteLocalBackup: (name: string) => call<void>('DeleteLocalBackup', name),
  findShares: () => call<ShareMeta[]>('FindShares'),
  receiveShare: (host: string, hosts: string[], code: string) => call<string>('ReceiveShare', host, hosts, code),
  setEncryption: (mode: string, password: string) => call<void>('SetEncryption', mode, password),
  unlock: (password: string) => call<void>('Unlock', password),
  restartAsAdmin: () => call<void>('RestartAsAdmin'),
  openDataDir: () => call<void>('OpenDataDir'),
  openCoreDir: () => call<void>('OpenCoreDir'),
  openURL: (url: string) => call<void>('OpenURL', url),
  quit: () => call<void>('Quit'),
  closeWindow: () => call<void>('CloseWindow'),
}

export const rt = {
  on(name: string, cb: (...data: any[]) => void): () => void {
    return w.runtime?.EventsOn?.(name, cb) ?? (() => {})
  },
  minimise: () => w.runtime?.WindowMinimise(),
  /** the window's own theme (the Mica tint follows it) */
  windowTheme: (dark: boolean) => (dark ? w.runtime?.WindowSetDarkTheme?.() : w.runtime?.WindowSetLightTheme?.()),
  toggleMaximise: () => w.runtime?.WindowToggleMaximise(),
  clipboardGet: (): Promise<string> => w.runtime?.ClipboardGetText() ?? Promise.resolve(''),
  clipboardSet: (text: string): Promise<boolean> => w.runtime?.ClipboardSetText(text) ?? Promise.resolve(false),
  /** files dropped on the window (Wails' file drop) */
  onFileDrop: (cb: (paths: string[]) => void) => w.runtime?.OnFileDrop?.((_x: number, _y: number, paths: string[]) => cb(paths), false),
}
