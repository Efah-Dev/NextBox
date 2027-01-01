// Checks how log lines are read (qml/LogLines.js): which are warnings and
// errors, and the domain names and addresses a line names.
//
//   node ui/tools/check-logs.mjs
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const qml = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'qml')
const strip = (f) => fs.readFileSync(path.join(qml, f), 'utf8').replace(/^\.(pragma|import).*$/gm, '')
const Log = new Function(strip('LogLines.js') + '\nreturn { isError, isWarn, counts, hosts }')()

let bad = 0
const eq = (what, got, want) => {
  if (JSON.stringify(got) !== JSON.stringify(want)) {
    bad++
    console.log(`${what}: got ${JSON.stringify(got)}, want ${JSON.stringify(want)}`)
  }
}

// ---- levels
const lines = [
  '20:41:02 [GUI] 已连接：Tokyo 01',
  '+0800 2026-12-20 20:41:02 INFO outbound/vless[Tokyo 01]: outbound connection to www.youtube.com:443',
  '+0800 2026-12-20 20:41:05 WARN outbound/hysteria2[Los Angeles 02]: connection to api.example.org:443 is slow',
  '+0800 2026-12-20 20:41:09 ERROR outbound/vless[Tokyo 01]: connection to rr3.example.com:443 failed: i/o timeout',
  '20:41:20 [GUI] 更新订阅失败：示例订阅（HTTP 502）',
  '+0800 2026-12-20 20:41:21 INFO router: found process path: C:\\Tools\\错误报告\\report.exe',
  '+0800 2026-12-20 20:41:22 INFO dns: exchanged warning.example.com',
  '+0800 2026-12-20 20:41:23 FATAL decode config: outbounds[3].server: missing',
  '+0800 2026-12-20 20:41:24 WARNING dns: lookup example.com: timeout',
]
eq('errors', lines.map(Log.isError), [false, false, false, true, true, false, false, true, false])
eq('warnings (errors are warnings too)', lines.map(Log.isWarn), [false, false, true, true, true, false, false, true, true])
// what the home page counts is what the log page's levels show
eq('counts', Log.counts(lines), { warn: lines.filter(Log.isWarn).length, error: lines.filter(Log.isError).length })
eq('counts of the sample', Log.counts(lines), { warn: 5, error: 3 })
eq('a word of the core\'s text is not a level', Log.isWarn('12:00:00 INFO dns: exchanged warning.example.com'), false)
eq('失败 in a line of the core is not an error', Log.isError('12:00:00 INFO router: match 失败.example.com'), false)
eq('no lines', Log.counts([]), { warn: 0, error: 0 })

// ---- hosts
const h = (l, most) => Log.hosts(l, most)
eq('a domain with its port', h(lines[1]), ['www.youtube.com'])
eq('the time in front is not an address', h('20:41:02 [GUI] 已连接：Tokyo 01'), [])
eq('an IPv4 address', h('12:00:00 ERROR dial tcp 203.0.113.8:443: i/o timeout'), ['203.0.113.8'])
eq('not an IPv4 address', h('12:00:00 INFO version 1.15.0 build 300.1.2.3'), [])
eq('IPv6 in brackets', h('12:00:00 INFO outbound connection to [2001:db8::1]:443'), ['2001:db8::1'])
eq('IPv6 written out', h('12:00:00 INFO from 2001:db8:85a3:0:0:8a2e:370:7334 ok'), ['2001:db8:85a3:0:0:8a2e:370:7334'])
eq('a time inside the line', h('12:00:00 INFO next try at 12:30:00'), [])
eq('a hardware address', h('12:00:00 INFO adapter aa:bb:cc:dd:ee:ff up'), [])
eq('a program path', h(lines[5]), [])
eq('a file of the core', h('12:00:00 INFO router: loaded geosite-cn.srs from config.json'), [])
eq('an address with a path', h('12:00:00 [GUI] 下载订阅失败: Get "https://sub.example.com/api/v1/client.txt?x=1": EOF'), ['sub.example.com'])
eq('a DNS server', h('12:00:00 INFO dns: exchange example.org. via h3://dns.example.net/dns-query'), ['example.org', 'dns.example.net'])
eq('a name of the code', h('12:00:00 ERROR panic in net.OpError at outbound.go:142 protocol/hysteria2.(*Outbound).DialContext(...)'), [])
eq('each once', h('12:00:00 INFO example.com -> example.com:443 -> EXAMPLE.com'), ['example.com'])
eq('three at most', h('12:00:00 INFO a.example.com b.example.com c.example.com d.example.com'), ['a.example.com', 'b.example.com', 'c.example.com'])
eq('as many as asked', h('12:00:00 INFO a.example.com b.example.com', 1), ['a.example.com'])
eq('a name and the address it has', h('12:00:00 INFO dns: lookup succeed for example.com: 198.51.100.7 2001:db8::7'), ['example.com', '198.51.100.7', '2001:db8::7'])
eq('nothing', h(''), [])

console.log(bad ? `${bad} checks failed` : 'log lines: all checks pass')
process.exit(bad ? 1 : 0)
