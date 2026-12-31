// Checks relative links, anchors and language pairs in the documentation.
// Run from anywhere: node scripts/docs/check.mjs
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, relative, resolve, sep } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const skipped = new Set(['.git', 'node_modules', 'dist', '_site', 'local', '.local', '.claude', '.codegraph'])
const repository = 'https://github.com/kywk/charlotte/blob/main/'
const problems = []
const name = file => relative(root, file).split(sep).join('/')

function walk(dir, found = []) {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    if (skipped.has(entry.name)) continue
    const path = join(dir, entry.name)
    if (entry.isDirectory()) walk(path, found)
    else if (entry.name.endsWith('.md')) found.push(path)
  }
  return found
}

const files = walk(root)
const texts = new Map(files.map(file => [file, readFileSync(file, 'utf8')]))
// Fenced code keeps its line breaks, so that line numbers stay right.
const prose = text => text.replace(/^( *)(`{3,}|~{3,})[^\n]*\n[\s\S]*?^\1\2[^\n]*$/gm, block => block.replace(/[^\n]/g, ''))

// Same anchors as GitHub.
const anchors = new Map()
function anchorsOf(file) {
  if (!anchors.has(file)) {
    const seen = new Map()
    const found = new Set()
    for (const [, heading] of prose(texts.get(file) ?? readFileSync(file, 'utf8')).matchAll(/^#{1,6} +(.+?) *#*$/gm)) {
      const slug = heading.replace(/\[([^\]]*)\]\([^)]*\)/g, '$1').toLowerCase()
        .replace(/[^\p{L}\p{M}\p{N}\p{Pc}\- ]/gu, '').replaceAll(' ', '-')
      const count = seen.get(slug) ?? 0
      seen.set(slug, count + 1)
      found.add(count ? `${slug}-${count}` : slug)
    }
    anchors.set(file, found)
  }
  return anchors.get(file)
}

function check(file, line, target, base) {
  const [path, hash] = target.split('#')
  const full = path ? resolve(base, decodeURIComponent(path)) : file
  if (full !== root && !full.startsWith(root + sep)) problems.push(`${name(file)}:${line} leaves the repository: ${target}`)
  else if (!existsSync(full)) problems.push(`${name(file)}:${line} missing file: ${target}`)
  else if (hash && full.endsWith('.md') && statSync(full).isFile() && !anchorsOf(full).has(decodeURIComponent(hash))) {
    problems.push(`${name(file)}:${line} missing anchor: ${target}`)
  }
}

let links = 0
for (const [file, text] of texts) {
  prose(text).split('\n').forEach((content, index) => {
    for (const [, target] of content.replace(/`[^`]*`/g, '').matchAll(/\]\(<?([^)\s>]+)>?(?: "[^"]*")?\)/g)) {
      links++
      if (target.startsWith(repository)) check(file, index + 1, target.slice(repository.length), root)
      else if (!/^[a-z][a-z\d+.-]*:/i.test(target)) check(file, index + 1, target, dirname(file))
    }
  })
}
// The website's links, and the versions of them in its language packs.
const locales = join(root, 'site/locales')
const pages = [join(root, 'site/index.html'), ...readdirSync(locales, { withFileTypes: true })
  .filter(entry => entry.isDirectory()).map(entry => join(locales, entry.name, 'link.json'))]
for (const page of pages) {
  readFileSync(page, 'utf8').split('\n').forEach((content, index) => {
    for (const [, target] of content.matchAll(/"(https:[^"]+)"/g)) {
      if (!target.startsWith(repository)) continue
      links++
      check(page, index + 1, target.slice(repository.length), root)
    }
  })
}

// Both versions exist and link to each other near the top.
function pair(english, chinese) {
  for (const [file, other] of [[english, chinese], [chinese, english]]) {
    if (!existsSync(other)) {
      problems.push(`${name(file)} has no counterpart: ${name(other)}`)
      return
    }
    const link = relative(dirname(file), other).split(sep).join('/')
    const label = other === english ? 'English' : '繁體中文'
    if (!texts.get(file).split('\n').slice(0, 12).join('\n').includes(`[${label}](${link})`)) {
      problems.push(`${name(file)} does not start with a link to ${name(other)}`)
    }
  }
  if (/\p{Script=Han}/u.test(texts.get(english).split('\n').find(line => line.startsWith('# ')) ?? '')) {
    problems.push(`${name(english)} is not in English`)
  }
}

let pairs = 0
const english = join(root, 'docs/en') + sep
for (const file of files) {
  if (file.endsWith(sep + 'README.md')) pair(file, file.replace(/\.md$/, '.zh-TW.md'))
  else if (file.endsWith(sep + 'README.zh-TW.md')) {
    if (existsSync(file.replace('.zh-TW.md', '.md'))) continue
    problems.push(`${name(file)} has no counterpart: README.md`)
  } else if (file.startsWith(english)) {
    const path = file.slice(english.length)
    // The glossary's Chinese version is at the root.
    pair(file, join(root, path === 'GLOSSARY.md' ? '' : 'docs', path))
  } else continue
  pairs++
}

if (problems.length) {
  console.error(problems.join('\n'))
  process.exit(1)
}
console.log(`docs: ${files.length} files, ${links} links and ${pairs} language pairs are fine`)
