// Checks that the interface guesses a node's country (qml/Places.js) exactly
// as the core does (internal/geo), over every word of places.json and a list
// of node names written the ways subscriptions write them.
//
//   node ui/tools/check-places.mjs        (from the repository root; needs Go)
import fs from 'node:fs'
import path from 'node:path'
import { execFileSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'

const here = path.dirname(fileURLToPath(import.meta.url))
const qml = path.join(here, '..', 'qml')
const strip = (f) => fs.readFileSync(path.join(qml, f), 'utf8').replace(/^\.(pragma|import).*$/gm, '')
const Data = new Function(strip('Data.js') + '\nreturn { places, countryNames, services, ruleKinds }')()
const Places = new Function('Data', strip('Places.js') + '\nreturn { guess, name, ofNode }')(Data)

const names = []
for (const [code, zh, en] of Data.places) {
  for (const w of [...zh, ...en]) names.push(w, `${w} 01`, `IPLC-${w}-专线`, `[${w}] x2`)
  names.push(code, `${code}-01`, `[${code}]`, `${code.toLowerCase()}-01`, `[${code.toLowerCase()}]`, `${code.toLowerCase()}1`, `${code.toLowerCase()}-lax-01`, `node ${code} premium`)
}
names.push(
  '🇭🇰 香港 01', '🇺🇸 US', '🇯🇵', 'Tokyo-BGP', 'tokyo', 'HKT 家宽', 'UK London', 'uk-01', 'GB 500GB', '剩余流量：123.45 GB', '流量 500GB',
  '套餐到期：2027-01-01', 'to-01', 'in-02', 'is 3', 'it-mil-01', 'no-osl-1', 'premium', 'Node', 'Auto', '最快', 'us', 'US', 'usa', 'USA-1',
  '美国 洛杉矶 CN2', '印尼 雅加达', '印度 孟买', '中国香港', '香港中转日本', 'Turkey', 'AR 阿根廷', 'ar-1', 'DE|Frankfurt', '(de)', '【jp】', '（kr）',
  'vless-reality', 'ss 2022', 'hysteria2 hk', 'HK2', 'hk2', 'sg-a1', 'a-sg-1', 'TW_Hinet', 'hinet', '台灣 Hinet 固网', 'RU Moscow', 'ru.example.com',
)
const core = execFileSync('go', ['run', './cmd/geoguess'], { input: names.join('\n') + '\n', cwd: path.join(here, '..', '..'), encoding: 'utf8' })
  .trim().split(/\r?\n/).map((s) => (s === '-' ? '' : s))
let bad = 0
names.forEach((n, i) => {
  const ui = Places.guess(n)
  if (ui !== core[i]) {
    if (bad++ < 30) console.log(`"${n}": interface ${ui || '-'}, core ${core[i] || '-'}`)
  }
})
console.log(bad ? `${bad} of ${names.length} names differ` : `${names.length} names: the interface and the core agree`)
process.exit(bad ? 1 : 0)
