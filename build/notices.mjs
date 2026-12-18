import { readFileSync, writeFileSync, readdirSync } from 'node:fs'
import { join } from 'node:path'
import { execFileSync } from 'node:child_process'

const text = (p) => readFileSync(p, 'utf8').trim().replace(/\r\n/g, '\n')
let all =
  'Agent Wrapped · Third-party software and typefaces\n\n' +
  (process.platform === 'darwin'
    ? 'These notices cover the macOS desktop build. WebKit and AppKit are provided by macOS.\n'
    : process.platform === 'linux'
      ? 'These notices cover the Linux desktop build. GTK and WebKitGTK are provided by the system.\n'
      : 'The following notices cover the Windows desktop build. The Microsoft Edge WebView2 Runtime is provided separately by the system.\n')
function notice(title, path, files) {
  if (!files.length) throw new Error('Check notices for ' + title)
  all += '\n' + '='.repeat(72) + '\n' + title + '\n'
  for (const f of files) all += '\n' + text(join(path, f)) + '\n'
}
const licenses = (path) =>
  readdirSync(path)
    .filter((s) => /^(LICENSE|NOTICE|COPYING|COPYRIGHT|OFL)(\.|-|$)/i.test(s))
    .sort()
const go = (...args) => execFileSync('go', args, { encoding: 'utf8' }).trim()
notice('Go ' + go('env', 'GOVERSION'), go('env', 'GOROOT'), ['LICENSE'])
const deps = go(
  'list',
  '-tags',
  process.platform === 'linux' ? 'desktop,production,webkit2_41' : 'desktop,production',
  '-deps',
  '-f',
  '{{if .Module}}{{.Module.Path}}|{{.Module.Version}}|{{.Module.Dir}}{{end}}',
  '.',
)
for (const line of [...new Set(deps.split(/\r?\n/))].sort()) {
  const [id, version, path] = line.split('|')
  if (!version || !path) continue
  notice(id + ' ' + version, path, licenses(path))
}
for (const name of ['react', 'react-dom', 'scheduler', 'lucide-react', '@fontsource-variable/manrope']) {
  const path = join('frontend/node_modules', name)
  const m = JSON.parse(text(join(path, 'package.json')))
  notice(name + ' ' + m.version, path, licenses(path))
}
if (process.platform === 'win32') {
  if (!process.env.NSISDIR) throw new Error('Set NSISDIR to your NSIS installation directory.')
  notice('NSIS installer', process.env.NSISDIR, ['COPYING'])
}
writeFileSync(process.argv[2] || 'THIRD_PARTY_NOTICES.txt', all)
