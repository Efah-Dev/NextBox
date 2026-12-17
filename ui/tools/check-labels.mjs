// Checks how routing steps and countries are named (qml/Labels.js,
// qml/Places.js) against what NextBox 2.7.0 shows for the same input.
//
//   node ui/tools/check-labels.mjs
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const qml = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'qml')
const strip = (f) => fs.readFileSync(path.join(qml, f), 'utf8').replace(/^\.(pragma|import).*$/gm, '')
const Data = new Function(strip('Data.js') + '\nreturn { places, countryNames, services, ruleKinds }')()
const Labels = new Function('Data', strip('Labels.js') + '\nreturn { match, rule, kind }')(Data)
const Places = new Function('Data', strip('Places.js') + '\nreturn { guess, name, ofNode }')(Data)

let bad = 0
const eq = (what, got, want) => {
  if (JSON.stringify(got) !== JSON.stringify(want)) {
    bad++
    console.log(`${what}: got ${JSON.stringify(got)}, want ${JSON.stringify(want)}`)
  }
}
const m = (match, rule = '') => Labels.match({ match, rule })

// a connection's step, as the core describes it (core.ConnMatch)
eq('a named rule', m({ source: 'rule', kind: 'suffix', name: '公司内网', values: ['corp.example'], count: 1 }), { text: '公司内网', tag: '' })
eq('a rule set', m({ source: 'rule', kind: 'set', name: '流媒体', count: 12 }), { text: '流媒体', tag: '规则集' })
eq('a rule set without a name', m({ source: 'rule', kind: 'set', count: 3 }), { text: '规则集', tag: '规则集' })
eq('a service rule', m({ source: 'rule', kind: 'geosite', app: 'netflix', values: ['netflix'], count: 1 }), { text: 'Netflix', tag: '' })
eq('one value', m({ source: 'rule', kind: 'suffix', values: ['example.com'], count: 1 }), { text: '域名 example.com', tag: '' })
eq('two values', m({ source: 'rule', kind: 'process', values: ['a.exe', 'b.exe'], count: 2 }), { text: '程序 a.exe, b.exe', tag: '' })
eq('many values', m({ source: 'rule', kind: 'cidr', values: ['1.1.1.1', '8.8.8.8', '9.9.9.9'], count: 7 }), { text: 'IP / IP 段 1.1.1.1, 8.8.8.8 等 7 个', tag: '' })
eq('the mainland scene', m({ source: 'scene', scene: 'cn' }), { text: '绕过中国大陆', tag: '场景' })
eq('the games scene', m({ source: 'scene', scene: 'games' }), { text: '游戏下载直连', tag: '场景' })
eq('LAN', m({ source: 'private' }), { text: '局域网和本机地址', tag: '' })
eq('TUN exclusions', m({ source: 'excluded' }), { text: 'TUN 排除网段', tag: '' })
eq('DNS', m({ source: 'dns' }), { text: 'DNS 查询', tag: '' })
eq('the rest', m({ source: 'final' }), { text: '其余流量', tag: '' })
eq('another rule of the core', m({ source: 'other' }, 'inbound=probe-in => route(direct)'), { text: 'inbound=probe-in', tag: '' })
eq('nothing known', m(undefined, ''), { text: '—', tag: '' })

// country names: Intl's, with the short ones NextBox uses
eq('US', Places.name('US', 'zh-CN'), '美国')
eq('HK', Places.name('HK', 'zh-CN'), '香港')
eq('AE', Places.name('AE', 'zh-TW'), '阿聯酋')
eq('JP in English', Places.name('JP', 'en'), 'Japan')
eq('an unknown code', Places.name('QQ', 'zh-CN'), 'QQ')
eq('no code', Places.name('', 'zh-CN'), '')

// a node's flag: the detection for the chosen source, else its name, else its last hop
eq('detected, same source', Places.ofNode({ name: 'Tokyo 01', country: 'US', countrySource: 'exit' }, 'exit'), 'US')
eq('detected by the other source: the name counts', Places.ofNode({ name: 'Tokyo 01', country: 'US', countrySource: 'server' }, 'exit'), 'JP')
eq('no source set means exit', Places.ofNode({ name: 'x', country: 'DE', countrySource: 'exit' }, undefined), 'DE')
eq('a chain: its last hop', Places.ofNode({ name: '链 A', members: [{ name: '香港 01' }, { name: 'x', country: 'SG', countrySource: 'exit' }] }, 'exit'), 'SG')
eq('a chain: its last hop by name', Places.ofNode({ name: '链 A', members: [{ name: '香港 01' }, { name: '美国 02' }] }, 'exit'), 'US')
eq('a chain whose last hop is gone', Places.ofNode({ name: '链 A', members: [{ name: '美国 02', missing: true }] }, 'exit'), '')
eq('nothing to go by', Places.ofNode({ name: 'premium' }, 'exit'), '')

console.log(bad ? `${bad} checks failed` : 'labels and countries: all checks pass')
process.exit(bad ? 1 : 0)
