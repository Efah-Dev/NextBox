// Finds the Simplified characters that the core's Traditional Chinese table (shared/i18n/zh-TW.json,
// read by internal/i18n and by NextBox for Android for its whole interface) does not know, by opencc-js:
// the table is written by hand and falls behind as texts are added ("連線被拒绝", found 2026-12-27).
//
//   (in a folder with opencc-js installed)  node <path>/tools/tw-table.mjs <NextBox for Windows> <NextBox for Android> [write]
//
// Without the third argument it only lists them; with one it adds them, leaving out the characters
// that argument holds ("_" for none).
import fs from 'node:fs'
import { createRequire } from 'node:module'
const OpenCC = createRequire(process.cwd() + '/x.js')('opencc-js')
const [win, and, write] = process.argv.slice(2)
const read = (p) => JSON.parse(fs.readFileSync(p, 'utf8'))
const twPath = win + '/shared/i18n/zh-TW.json'
const tw = read(twPath), twa = read(and + '/core/nextbox/mobile/i18n/zh-TW-android.json')
const known = new Set([...tw.chars.from, ...twa.chars.from])
const texts = [...Object.keys(read(win + '/shared/i18n/en.json')), ...Object.keys(read(and + '/core/nextbox/mobile/i18n/en-android.json'))]
const one = OpenCC.Converter({ from: 'cn', to: 'tw' })
const used = new Set(); for (const t of texts) for (const c of t) if (/\p{Script=Han}/u.test(c)) used.add(c)
const pairs = []; for (const c of [...used].sort()) { if (known.has(c)) continue; const t = one(c); if (t !== c && [...t].length === 1) pairs.push([c, t]) }
console.log('texts', texts.length, 'characters', used.size, 'missing pairs', pairs.length)
console.log(pairs.map(p => p[0] + p[1]).join(' '))
if (write) {
  const skip = new Set(write.split(''))
  const add = pairs.filter(p => !skip.has(p[0]))
  // the file keeps its own layout: only the two strings grow
  let s = fs.readFileSync(twPath, 'utf8')
  const from = tw.chars.from + add.map(p => p[0]).join(''), to = tw.chars.to + add.map(p => p[1]).join('')
  if (!s.includes(JSON.stringify(tw.chars.from)) || !s.includes(JSON.stringify(tw.chars.to))) throw new Error('the strings are not in the file as JSON writes them')
  s = s.replace(JSON.stringify(tw.chars.from), () => JSON.stringify(from)).replace(JSON.stringify(tw.chars.to), () => JSON.stringify(to))
  fs.writeFileSync(twPath, s); console.log('added', add.length, 'pairs; left out', [...skip].join(''))
}
