// Writes assets/flags/<CODE>.svg, one drawing per country flag, from the
// colour layers of the Twemoji Country Flags font (the same art the web
// interface showed). Qt lays that font out but does not paint its colour
// layers, so the interface shows these drawings instead.
//
//   npm i fontkit   (anywhere), then:   node tools/gen-flags.mjs <TwemojiCountryFlags.ttf>
//
// Twemoji graphics: Copyright Twitter, Inc and other contributors, CC-BY 4.0.
import { createRequire } from 'node:module'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const require = createRequire(path.join(process.cwd(), 'x.js'))
const fontkit = require('fontkit')
const font = fontkit.openSync(process.argv[2])
const out = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'assets', 'flags')
fs.mkdirSync(out, { recursive: true })

const hex = (c) => '#' + [c.red, c.green, c.blue].map((v) => v.toString(16).padStart(2, '0')).join('')
const A = 'A'.charCodeAt(0)
let count = 0
for (let i = 0; i < 26; i++) {
  for (let j = 0; j < 26; j++) {
    const code = String.fromCharCode(A + i, A + j)
    const run = font.layout(String.fromCodePoint(0x1f1e6 + i, 0x1f1e6 + j))
    const g = run.glyphs[0]
    // a pair without a flag stays two letters
    if (run.glyphs.length !== 1 || !g.layers || !g.layers.length) continue
    const paths = g.layers
      .map((l) => {
        const o = l.color.alpha < 255 ? ` fill-opacity="${(l.color.alpha / 255).toFixed(3)}"` : ''
        return `<path fill="${hex(l.color)}"${o} d="${l.glyph.path.toSVG()}"/>`
      })
      .join('')
    // the font's units: 512 wide, the flag between y 7 and 377, y pointing up
    const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 384"><g transform="translate(0 384) scale(1 -1)">${paths}</g></svg>\n`
    fs.writeFileSync(path.join(out, code + '.svg'), svg)
    count++
  }
}
console.log(count + ' flags')
