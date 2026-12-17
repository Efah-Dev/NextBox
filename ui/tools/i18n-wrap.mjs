// Wraps every Chinese text of the QML files in I18n.t("…") (and in t("…") in
// Labels.js and Format.js), so that it shows in the chosen language. Texts
// already wrapped are left alone: run it again after adding texts.
//
//   node tools/i18n-wrap.mjs
import fs from 'node:fs'
import path from 'node:path'
import { files } from './i18n-extract.mjs'

const cjk = /[㐀-鿿]/
let count = 0
for (const f of files) {
  const base = path.basename(f)
  const isJS = base.endsWith('.js')
  if (isJS && !['Labels.js', 'Format.js'].includes(base)) continue
  const call = isJS ? 't(' : 'I18n.t('
  const out = fs.readFileSync(f, 'utf8').split('\n').map((line) => {
    if (/^\s*\/\//.test(line)) return line
    // the code part of the line: a trailing comment is not touched
    return line.replace(/"((?:[^"\\\n]|\\.)*)"/g, (m, body, at) => {
      if (!cjk.test(body) || body.startsWith('file:')) return m
      if (line.slice(0, at).endsWith(call)) return m
      // inside a comment at the end of the line
      const before = line.slice(0, at)
      if (/(^|[^:"])\/\/(?=(?:[^"]*"[^"]*")*[^"]*$)/.test(before)) return m
      count++
      return call + m + ')'
    })
  }).join('\n')
  fs.writeFileSync(f, out)
}
console.log(count + ' texts wrapped')
