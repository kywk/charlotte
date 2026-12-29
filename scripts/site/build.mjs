#!/usr/bin/env node
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { cpSync, existsSync, mkdirSync, readFileSync, renameSync, rmSync, writeFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..', '..')
const args = process.argv.slice(2)

let outArg = '_site'
for (let i = 0; i < args.length; i++) {
  if (args[i] === '--out' && args[i + 1]) {
    outArg = args[++i]
  } else if (args[i]?.startsWith('--out=')) {
    outArg = args[i].slice('--out='.length)
  }
}

const outDir = resolve(process.cwd(), outArg)
const siteDir = join(root, 'site')
const webDir = join(root, 'web')
const demoOutDir = join(outDir, 'demo')

const requiredSiteFiles = [
  'index.html',
  'styles.css',
  'frame.css',
  'app.js',
  '.nojekyll',
  join('brand', 'favicon.svg'),
  join('brand', 'mark.svg'),
  join('brand', 'login-art.png'),
]

for (const rel of requiredSiteFiles) {
  const full = join(siteDir, rel)
  if (!existsSync(full)) {
    throw new Error(`Missing required site asset: ${full}`)
  }
}

execFileSync(process.execPath, ['--check', join(siteDir, 'app.js')], { stdio: 'inherit' })

rmSync(outDir, { recursive: true, force: true })
mkdirSync(outDir, { recursive: true })
cpSync(siteDir, outDir, { recursive: true })

const homepage = join(outDir, 'index.html')
const html = readFileSync(homepage, 'utf8').replace(
  /(?:href|src)="\.\/([\w./-]+\.(?:css|js))"/g,
  (attribute, file) => {
    const version = createHash('sha256').update(readFileSync(join(outDir, file))).digest('hex').slice(0, 16)
    return attribute.slice(0, -1) + '?v=' + version + '"'
  },
)
writeFileSync(homepage, html)

mkdirSync(demoOutDir, { recursive: true })
const viteBin = join(webDir, 'node_modules', '.bin', process.platform === 'win32' ? 'vite.cmd' : 'vite')
if (!existsSync(viteBin)) {
  throw new Error(`Missing Vite binary at ${viteBin}. Run npm ci --prefix web first.`)
}

execFileSync(viteBin, ['build', '--config', 'vite.demo.config.ts', '--outDir', demoOutDir, '--emptyOutDir'], {
  cwd: webDir,
  stdio: 'inherit',
})

const demoHtml = join(demoOutDir, 'demo.html')
const demoIndex = join(demoOutDir, 'index.html')
if (!existsSync(demoHtml)) {
  throw new Error(`Expected demo entrypoint not produced at ${demoHtml}`)
}
renameSync(demoHtml, demoIndex)

console.log(`Built Charlotte site and synthetic demo at ${outDir}`)
