#!/usr/bin/env node
// check-i18n guards the translation catalogue: every locale must carry exactly
// the keys of en-US.json, no value may be empty, and every key the SPA asks for
// must exist. Run with `npm run check:i18n`; a non-zero exit fails the build.
import { readFileSync, readdirSync, statSync } from 'node:fs'
import { dirname, join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))
const root = join(here, '..')
const localesDir = join(root, 'src', 'i18n', 'locales')
const sourceDir = join(root, 'src')
const reference = 'en-US'

const readCatalog = (locale) =>
  JSON.parse(readFileSync(join(localesDir, `${locale}.json`), 'utf8'))

const referenceMessages = readCatalog(reference)
const referenceKeys = Object.keys(referenceMessages)

const locales = readdirSync(localesDir)
  .filter((name) => name.endsWith('.json'))
  .map((name) => name.slice(0, -'.json'.length))
  .sort()

// walk collects the source files so the usage scan stays in sync with the tree.
function walk(dir) {
  const found = []
  for (const name of readdirSync(dir)) {
    const full = join(dir, name)
    if (statSync(full).isDirectory()) {
      found.push(...walk(full))
      continue
    }
    if (/\.(ts|vue)$/.test(name)) {
      found.push(full)
    }
  }
  return found
}

// usedKeys extracts t('some.key') from the components and views.
const usedKeys = new Map()
for (const file of walk(sourceDir)) {
  const text = readFileSync(file, 'utf8')
  for (const match of text.matchAll(/\bt\('([a-zA-Z0-9_.]+)'\)/g)) {
    const key = match[1]
    if (key === 'script') {
      continue // document.createElement('script') is not a translation key
    }
    if (!usedKeys.has(key)) {
      usedKeys.set(key, relative(root, file))
    }
  }
}

let failures = 0

if (!locales.includes(reference)) {
  console.error(`✗ missing the reference catalogue ${reference}.json`)
  failures += 1
}

for (const locale of locales) {
  const messages = readCatalog(locale)
  const keys = Object.keys(messages)
  const missing = referenceKeys.filter((key) => !(key in messages))
  const extra = keys.filter((key) => !(key in referenceMessages))
  const empty = keys.filter((key) => typeof messages[key] !== 'string' || messages[key].trim() === '')
  if (!missing.length && !extra.length && !empty.length) {
    console.log(`✓ ${locale} — ${keys.length} keys`)
    continue
  }
  failures += 1
  console.error(`✗ ${locale}`)
  if (missing.length) console.error(`  missing: ${missing.join(', ')}`)
  if (extra.length) console.error(`  extra:   ${extra.join(', ')}`)
  if (empty.length) console.error(`  empty:   ${empty.join(', ')}`)
}

const unknown = [...usedKeys.keys()].filter((key) => !(key in referenceMessages))
if (unknown.length) {
  failures += 1
  console.error(`✗ ${reference}.json has no entry for:`)
  for (const key of unknown) {
    console.error(`  ${key} (${usedKeys.get(key)})`)
  }
}

const unused = referenceKeys.filter((key) => !usedKeys.has(key))
if (unused.length) {
  // Unused keys are a warning, not a failure: the catalogue is also the
  // contract for API error messages the server may return later.
  console.warn(`! ${unused.length} key(s) not referenced by the SPA: ${unused.join(', ')}`)
}

if (failures) {
  console.error(`\ni18n check failed (${failures} problem${failures === 1 ? '' : 's'}).`)
  process.exit(1)
}

console.log(`\ni18n check passed for ${locales.length} locales.`)
