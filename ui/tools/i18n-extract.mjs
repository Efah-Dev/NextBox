// Lists every piece of Chinese text in the interface's QML and JS files
// (string literals with a CJK character), with the English and Traditional
// Chinese it has in i18n/strings.json, and reports the ones that have none.
//
//   node tools/i18n-extract.mjs            report
//   node tools/i18n-extract.mjs --missing  print the missing ones as JSON
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const here = path.dirname(fileURLToPath(import.meta.url))
const qml = path.join(here, '..', 'qml')
const files = []
const walk = (d) => fs.readdirSync(d, { withFileTypes: true }).forEach((e) => {
  const p = path.join(d, e.name)
  if (e.isDirectory()) walk(p)
  else if (/\.(qml|js)$/.test(e.name) && !['Data.js', 'Strings.js', 'Api.qml', 'Mock.qml', 'I18n.qml'].includes(e.name)) files.push(p)
})
walk(qml)
export const literal = /"((?:[^"\\\n]|\\.)*)"/g
export const cjk = /[㐀-鿿]/
const found = new Map()
for (const f of files) {
  // comments hold no text of the interface
  const src = fs.readFileSync(f, 'utf8').split('\n').filter((l) => !/^\s*\/\//.test(l)).join('\n')
  for (const m of src.matchAll(literal)) {
    if (!cjk.test(m[1])) continue
    const text = JSON.parse('"' + m[1] + '"')
    if (!found.has(text)) found.set(text, path.relative(qml, f))
  }
}
const tablePath = path.join(here, '..', 'i18n', 'strings.json')
const table = fs.existsSync(tablePath) ? JSON.parse(fs.readFileSync(tablePath, 'utf8')) : {}
const missing = [...found.keys()].filter((k) => !table[k] || !table[k].en)
if (process.argv.includes('--missing')) console.log(JSON.stringify(missing, null, 0))
else console.log(`${found.size} texts in ${files.length} files, ${missing.length} without English`)
export { found, files }
