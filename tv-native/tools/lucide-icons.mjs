// Usage, from the repository root:
//   node tv-native/tools/lucide-icons.mjs $PWD/frontend/node_modules/lucide-react/dist/esm/icons tv-native/app/src/main/res/drawable search x …
// Turns lucide icons into Android vector drawables: every SVG element becomes a stroked path.
import { readFileSync, writeFileSync } from 'node:fs'
const [src, out, ...names] = process.argv.slice(2)
const n = (v) => Number(v ?? 0)
function rect(a) {
  const x = n(a.x), y = n(a.y), w = n(a.width), h = n(a.height)
  const rx = Math.min(n(a.rx ?? a.ry), w / 2), ry = Math.min(n(a.ry ?? a.rx), h / 2)
  if (!rx) return `M${x},${y}h${w}v${h}h${-w}z`
  return `M${x + rx},${y}h${w - 2 * rx}a${rx},${ry} 0 0 1 ${rx},${ry}v${h - 2 * ry}a${rx},${ry} 0 0 1 ${-rx},${ry}h${-(w - 2 * rx)}a${rx},${ry} 0 0 1 ${-rx},${-ry}v${-(h - 2 * ry)}a${rx},${ry} 0 0 1 ${rx},${-ry}z`
}
function ellipse(cx, cy, rx, ry) {
  return `M${cx - rx},${cy}a${rx},${ry} 0 1 0 ${2 * rx},0a${rx},${ry} 0 1 0 ${-2 * rx},0z`
}
function d([tag, a]) {
  switch (tag) {
    case 'path': return a.d
    case 'circle': return ellipse(n(a.cx), n(a.cy), n(a.r), n(a.r))
    case 'ellipse': return ellipse(n(a.cx), n(a.cy), n(a.rx), n(a.ry))
    case 'line': return `M${a.x1},${a.y1}L${a.x2},${a.y2}`
    case 'rect': return rect(a)
    case 'polyline': case 'polygon': {
      const p = a.points.trim().split(/[\s,]+/)
      let s = `M${p[0]},${p[1]}`
      for (let i = 2; i < p.length; i += 2) s += `L${p[i]},${p[i + 1]}`
      return tag === 'polygon' ? s + 'z' : s
    }
    default: throw new Error(`${tag} is not handled`)
  }
}
for (const name of names) {
  // An old name is a file that re-exports the icon under its new one.
  let file = `${src}/${name}.mjs`
  const alias = /export \{ default \} from '\.\/([\w-]+)\.mjs'/.exec(readFileSync(file, 'utf8'))
  if (alias) file = `${src}/${alias[1]}.mjs`
  const { __iconData } = await import(file)
  const paths = __iconData.node.map((e) =>
    `    <path android:pathData="${d(e)}" android:fillColor="#00000000" android:strokeColor="#f3f1ec"\n        android:strokeWidth="2" android:strokeLineCap="round" android:strokeLineJoin="round" />`).join('\n')
  const xml = `<?xml version="1.0" encoding="utf-8"?>
<!-- lucide "${name}" (ISC, assets/LICENSE-lucide.txt). -->
<vector xmlns:android="http://schemas.android.com/apk/res/android"
    android:width="24dp" android:height="24dp" android:viewportWidth="24" android:viewportHeight="24">
${paths}
</vector>
`
  writeFileSync(`${out}/ic_${name.replaceAll('-', '_')}.xml`, xml)
}
