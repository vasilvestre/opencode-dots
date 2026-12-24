// Generates the GitHub Pages page from the repository itself, so nothing on
// the site can drift from what ships. Run: node site/build.mjs
import fs from 'node:fs'
import path from 'node:path'

const HERE = path.dirname(new URL(import.meta.url).pathname)
const ROOT = path.join(HERE, '..')
const OUT = path.join(ROOT, 'site', 'dist')
const REPO = 'https://github.com/vasilvestre/opencode-dots'

const esc = (s) =>
  String(s)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;')

const rich = (s) => esc(s).replace(/`([^`]+)`/g, '<code>$1</code>')

// One sentence, without the quoting that reads badly once the list is inline.
const short = (desc) =>
  desc
    .split(/(?<=\.)\s/)[0]
    .replace(/^["']/, '')
    .replace(/["']$/, '')

const plainMd = (s) =>
  s
    .replace(/\[([^\]]+)\]\([^)]+\)/g, '$1')
    .replace(/\*\*([^*]+)\*\*/g, '$1')
    .replace(/\s+/g, ' ')
    .trim()

// The first paragraph after a heading, without the heading itself.
function firstProse(text) {
  const buf = []
  for (const line of text.split('\n')) {
    if (line.startsWith('#')) {
      if (buf.length) break
      continue
    }
    const clean = line.replace(/^>\s?/, '').trim()
    if (!clean) {
      if (buf.length) break
      continue
    }
    buf.push(clean)
  }
  return buf.join(' ')
}

const read = (...parts) => fs.readFileSync(path.join(ROOT, ...parts), 'utf8')

const readme = read('README.md')
const title = readme.match(/^# (.+)$/m)?.[1] ?? 'opencode-dots'
const readmeLead = readme
  .replace(/^# .+\n+/, '')
  .split(/\n\s*\n/)[0]
  .replace(/\s+/g, ' ')
  .trim()
const leadSentences = readmeLead.split(/(?<=\.)\s+/)
const tagline = leadSentences[0]
// The page escapes this text, so a Markdown link keeps only its label.
const heroSub = leadSentences.slice(1).join(' ').replace(/\[([^\]]+)\]\([^)]+\)/g, '$1')

// Workflows: first comment paragraph of each YAML file, plus the trigger
// table from docs/workflows.md when the workflow is public.
const workflowMeta = new Map()
for (const line of read('docs', 'workflows.md').split('\n')) {
  const m = line.match(/^\| `([a-z0-9-]+)` \| (.+?) \| (.+?) \| (.+?) \|$/)
  if (m) workflowMeta.set(m[1], { trigger: m[2], agent: m[3], push: m[4] })
}

// The header comment sits before or after the name and version keys.
function yamlSummary(text) {
  const para = []
  for (const line of text.split('\n')) {
    if (line.startsWith('#')) {
      const body = line.replace(/^#\s?/, '').trim()
      if (body) para.push(body)
      else if (para.length) break
      continue
    }
    if (para.length) break
  }
  return para.join(' ')
}

// Hidden helpers (`_name`) stay out of the public catalog: another workflow
// calls them and the dashboard hides them by convention (ADR 0021).
const workflows = fs
  .readdirSync(path.join(ROOT, 'workflows'))
  .filter((f) => f.endsWith('.yaml') && !f.startsWith('_'))
  .sort()
  .map((f) => {
    const name = f.replace(/\.yaml$/, '')
    const summary = yamlSummary(read('workflows', f))
    return {
      file: f,
      name,
      desc: plainMd(summary.split(/(?<=\.)\s+/).slice(0, 2).join(' ')),
      ...workflowMeta.get(name),
    }
  })

// Extensions: H1 and first paragraph of each extension README.
const extensions = fs
  .readdirSync(path.join(ROOT, 'extensions'), { withFileTypes: true })
  .filter((e) => e.isDirectory() && fs.existsSync(path.join(ROOT, 'extensions', e.name, 'README.md')))
  .map((e) => {
    const text = read('extensions', e.name, 'README.md')
    const heading = text.match(/^# (.+)$/m)?.[1] ?? e.name
    const desc = short(plainMd(firstProse(text.replace(/^#[^\n]*\n+/, ''))))
    const tickPath = path.join(ROOT, 'extensions', e.name, 'tick.tasks')
    const tick = fs.existsSync(tickPath)
      ? fs
          .readFileSync(tickPath, 'utf8')
          .split('\n')
          .filter((l) => l.trim() && !l.startsWith('#'))
          .map((l) => l.split(/\s+/)[0])
      : []
    return { dir: e.name, heading, desc, tick }
  })
  .sort((a, b) => a.dir.localeCompare(b.dir))

// Go commands: first paragraph of the package comment in cmd/*/main.go.
function goSummary(text, name) {
  const lines = []
  for (const line of text.split('\n')) {
    if (line.startsWith('//')) lines.push(line.replace(/^\/\/\s?/, '').trim())
    else if (line.startsWith('package ')) break
    else if (line.trim() === '' && lines.length) break
    else if (line.trim() !== '') break
  }
  const para = []
  for (const line of lines) {
    if (!line) break
    para.push(line)
  }
  const joined = para.join(' ')
  const m = joined.match(new RegExp(`^Command ${name} (.*)$`, 's'))
  const desc = m ? m[1] : joined
  return desc.charAt(0).toUpperCase() + desc.slice(1)
}

const tools = fs
  .readdirSync(path.join(ROOT, 'cmd'), { withFileTypes: true })
  .filter((e) => e.isDirectory() && fs.existsSync(path.join(ROOT, 'cmd', e.name, 'main.go')))
  .map((e) => ({
    name: e.name,
    desc: short(goSummary(read('cmd', e.name, 'main.go'), e.name)),
  }))
  .sort((a, b) => a.name.localeCompare(b.name))

// Docs: H1 and first paragraph of each docs/*.md.
const docs = fs
  .readdirSync(path.join(ROOT, 'docs'))
  .filter((f) => f.endsWith('.md') && f !== 'README.md')
  .sort()
  .map((f) => {
    const text = read('docs', f)
    const heading = text.match(/^# (.+)$/m)?.[1] ?? f.replace(/\.md$/, '')
    const desc = short(plainMd(firstProse(text.replace(/^#[^\n]*\n+/, ''))))
    return { file: f, name: f.replace(/\.md$/, ''), heading, desc }
  })

// Decisions: the index table of ADR/README.md.
const adrs = read('ADR', 'README.md')
  .split('\n')
  .map((line) =>
    line.match(/^\| \[(\d{4})\]\(([^)]+\.md)\) \| (.+?) \| (.+?) \| (\d{4}-\d{2}-\d{2}) \|$/),
  )
  .filter(Boolean)
  .map((m) => ({
    num: m[1],
    file: m[2],
    adrTitle: m[3],
    status: m[4],
    date: m[5],
  }))

const total = workflows.length + extensions.length + tools.length + docs.length + adrs.length

const ICONS = {
  grid: '<rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/>',
  terminal: '<path d="m4 17 6-6-6-6"/><path d="M12 19h8"/>',
  sparkles: '<path d="M12 3l1.9 5.1L19 10l-5.1 1.9L12 17l-1.9-5.1L5 10l5.1-1.9L12 3Z"/><path d="M19 17v4M17 19h4"/>',
  file: '<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8Z"/><path d="M14 2v6h6"/><path d="M8 13h8M8 17h5"/>',
  box: '<path d="M21 8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16Z"/><path d="m3.3 7 8.7 5 8.7-5"/><path d="M12 22V12"/>',
  monitor: '<rect x="2" y="3" width="20" height="14" rx="2"/><path d="M8 21h8"/><path d="M12 17v4"/>',
  search: '<circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/>',
  copy: '<rect x="9" y="9" width="12" height="12" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>',
  check: '<path d="m5 12 5 5L20 7"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M4.93 19.07l1.41-1.41M17.66 6.34l1.41-1.41"/>',
  moon: '<path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8Z"/>',
  menu: '<path d="M4 7h16M4 12h16M4 17h16"/>',
  close: '<path d="M6 6l12 12M18 6 6 18"/>',
  arrow: '<path d="M7 17 17 7"/><path d="M8 7h9v9"/>',
  tick: '<path d="m5 12 5 5L20 7"/>',
  shield: '<path d="M12 22s8-3.5 8-10V5l-8-3-8 3v7c0 6.5 8 10 8 10Z"/>',
}

const icon = (name, cls = '') =>
  `<svg${cls ? ` class="${cls}"` : ''} viewBox="0 0 24 24" width="24" height="24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${ICONS[name]}</svg>`

const ghIcon =
  '<svg viewBox="0 0 24 24" width="24" height="24" fill="currentColor" aria-hidden="true"><path d="M12 .5C5.65.5.5 5.65.5 12a11.5 11.5 0 0 0 7.86 10.92c.58.1.79-.25.79-.56v-2c-3.2.7-3.87-1.36-3.87-1.36-.53-1.34-1.29-1.7-1.29-1.7-1.05-.72.08-.7.08-.7 1.16.08 1.77 1.19 1.77 1.19 1.04 1.78 2.72 1.27 3.38.97.1-.75.4-1.27.73-1.56-2.55-.29-5.23-1.28-5.23-5.68 0-1.26.45-2.29 1.19-3.1-.12-.29-.52-1.46.11-3.05 0 0 .96-.31 3.15 1.18a10.9 10.9 0 0 1 5.74 0c2.18-1.49 3.14-1.18 3.14-1.18.63 1.59.23 2.76.11 3.05.74.81 1.19 1.84 1.19 3.1 0 4.41-2.69 5.38-5.25 5.67.41.36.78 1.06.78 2.13v3.16c0 .31.21.67.8.56A11.5 11.5 0 0 0 23.5 12C23.5 5.65 18.35.5 12 .5Z"/></svg>'

const copyBtn = (label, { copy, target, aria } = {}) =>
  `<button type="button" class="copy-btn" ${
    copy ? `data-copy="${esc(copy)}"` : `data-copy-target="${esc(target)}"`
  } aria-label="${esc(aria ?? label)}" title="${esc(aria ?? label)}">${icon('copy', 'icon-copy')}${icon('check', 'icon-check')}<span class="copy-text">${esc(label)}</span></button>`

const outLink = (href, label, { mono = false } = {}) =>
  `<a class="mini-link" href="${esc(href)}" target="_blank" rel="noopener">${
    mono ? `<span class="path">${esc(label)}</span>` : esc(label)
  }${icon('arrow')}</a>`

const card = ({ kind, search, head, desc, foot, cls = '' }) => `<article class="card${cls ? ` ${cls}` : ''}" data-card data-kind="${esc(kind)}" data-search="${esc(search.toLowerCase())}">
  <div class="card-head">${head}</div>
  <p class="card-desc">${rich(desc)}</p>
  <div class="card-foot">${foot}</div>
</article>`

const workflowCards = workflows
  .map((w) => {
    const href = `${REPO}/blob/main/workflows/${w.file}`
    const pills = w.agent === 'no' ? '<span class="pill pill-neutral">shell only</span>' : ''
    const head = `<h3 class="card-title"><a href="${href}" target="_blank" rel="noopener"><code>${esc(w.name)}</code></a></h3>${
      pills ? `<span class="card-tags">${pills}</span>` : ''
    }`
    return card({
      kind: 'workflow',
      search: [w.name, w.desc, w.trigger, 'workflow workflows'].filter(Boolean).join(' '),
      head,
      desc: w.desc,
      foot: outLink(href, `workflows/${w.file}`, { mono: true }),
    })
  })
  .join('\n')

const extensionCards = extensions
  .map((e) => {
    const href = `${REPO}/tree/main/extensions/${e.dir}`
    const head = `<h3 class="card-title"><a href="${href}" target="_blank" rel="noopener"><code>${esc(e.dir)}</code></a></h3><span class="pill pill-ver">${esc(e.heading)}</span>`
    return card({
      kind: 'extension',
      search: [e.dir, e.heading, e.desc, e.tick.join(' '), 'extension extensions'].join(' '),
      head,
      desc: e.desc,
      foot: outLink(href, `extensions/${e.dir}`, { mono: true }),
    })
  })
  .join('\n')

const toolIcons = { dashboard: 'monitor', dots: 'terminal', health: 'shield', repos: 'grid', worker: 'box' }
const toolCards = tools
  .map((t) => {
    const href = `${REPO}/tree/main/cmd/${t.name}`
    return card({
      kind: 'tool',
      cls: 'feature-card',
      search: [t.name, t.desc, 'go command tool cmd'].join(' '),
      head: `<span class="icon-tile">${icon(toolIcons[t.name] ?? 'terminal')}</span><h3 class="feature-title"><a href="${href}" target="_blank" rel="noopener"><code>${esc(t.name)}</code></a></h3><span class="pill pill-neutral">go</span>`,
      desc: t.desc,
      foot: outLink(href, `cmd/${t.name}`, { mono: true }),
    })
  })
  .join('\n')

const docCards = docs
  .map((d) => {
    const href = `${REPO}/blob/main/docs/${d.file}`
    const head = `<h3 class="card-title"><a href="${href}" target="_blank" rel="noopener">${esc(d.heading)}</a></h3>`
    return card({
      kind: 'doc',
      search: [d.name, d.heading, d.desc, 'doc docs documentation guide'].join(' '),
      head,
      desc: d.desc,
      foot: outLink(href, `docs/${d.file}`, { mono: true }),
    })
  })
  .join('\n')

const adrCards = adrs
  .map((a) => {
    const href = `${REPO}/blob/main/ADR/${a.file}`
    const pillClass = /^accepted/.test(a.status)
      ? 'pill-ver'
      : /^proposed|^rejected/.test(a.status)
        ? 'pill-warn'
        : 'pill-neutral'
    const head = `<h3 class="card-title"><a href="${href}" target="_blank" rel="noopener"><code>${esc(a.num)}</code></a></h3><span class="card-tags"><span class="pill ${pillClass}">${esc(a.status)}</span></span>`
    return card({
      kind: 'decision',
      search: [a.num, a.adrTitle, a.status, a.date, 'adr decision decisions record'].join(' '),
      head,
      desc: a.adrTitle,
      foot: `${outLink(href, `ADR/${a.file}`, { mono: true })}<span class="foot-spacer"></span><span class="pill pill-neutral">${esc(a.date)}</span>`,
    })
  })
  .join('\n')

const section = ({ id, kind, iconName, heading, subtitle, body, gridClass = 'grid' }) => `<section class="section" id="${id}" data-section="${kind}">
  <div class="wrap">
    <div class="section-head">
      <span class="section-icon">${icon(iconName)}</span>
      <div>
        <h2>${heading} <span class="count" data-count>0</span></h2>
        <p>${subtitle}</p>
      </div>
    </div>
    <div class="${gridClass}">
${body}
    </div>
  </div>
</section>`

const workflowSection = section({
  id: 'workflows',
  kind: 'workflow',
  iconName: 'grid',
  heading: 'Example workflows',
  subtitle: 'Two fixed <code>awf</code> state machines to read and copy. The workflows that review, fix and tend live in your private pack (<a href="' + REPO + '/blob/main/docs/pack.md" target="_blank" rel="noopener">docs/pack.md</a>).',
  body: workflowCards,
})

const extensionSection = section({
  id: 'extensions',
  kind: 'extension',
  iconName: 'box',
  heading: 'Example extension',
  subtitle: 'One folder per integration: its schedule, its commands and its settings. Copy it; ship your own integrations in your pack.',
  body: extensionCards,
})

const toolSection = section({
  id: 'tools',
  kind: 'tool',
  iconName: 'terminal',
  heading: 'Tools',
  subtitle: 'The Go commands built by <code>make go-build</code>, each a single job: serve, inspect, check, generate or work.',
  body: toolCards,
  gridClass: 'grid tool-grid',
})

const docSection = section({
  id: 'docs',
  kind: 'doc',
  iconName: 'file',
  heading: 'Docs',
  subtitle: 'What is built, how to run it, and what it does not do. Start with the <a href="' + REPO + '/blob/main/docs/README.md" target="_blank" rel="noopener">docs index</a>.',
  body: docCards,
})

const adrSection = section({
  id: 'decisions',
  kind: 'decision',
  iconName: 'shield',
  heading: 'Decisions',
  subtitle: 'One record per choice between reasonable designs. An accepted record is never rewritten; a new one supersedes it.',
  body: adrCards,
})

const navItems = [
  ['#install', 'Quick start'],
  ['#workflows', 'Workflows'],
  ['#extensions', 'Extensions'],
  ['#tools', 'Tools'],
  ['#docs', 'Docs'],
  ['#decisions', 'Decisions'],
]

const navLinks = navItems.map(([href, label]) => `<a href="${href}" data-nav-link>${label}</a>`).join('\n      ')
const mobileLinks = navItems.map(([href, label]) => `<a href="${href}" data-nav-link>${label}</a>`).join('\n    ')

const chips = [
  ['all', 'All', total],
  ['workflow', 'Workflows', workflows.length],
  ['extension', 'Extensions', extensions.length],
  ['tool', 'Tools', tools.length],
  ['doc', 'Docs', docs.length],
  ['decision', 'Decisions', adrs.length],
]
  .map(
    ([value, label, count]) =>
      `<button type="button" class="chip" data-filter="${value}" aria-pressed="${value === 'all'}">${label} <span class="chip-count" data-chip-count>${count}</span></button>`,
  )
  .join('\n        ')

// The five kinds, each a card that jumps to its list.
const kinds = [
  ['#workflows', workflows.length, 'workflow', 'State machines to copy', 'Fixed awf workflows to read and reuse. Yours live in a private pack.'],
  ['#extensions', extensions.length, 'extension', 'Plug in a service', 'One folder per integration: its schedule, its commands and its settings.'],
  ['#tools', tools.length, 'tool', 'One job each', 'Go commands that serve, inspect, check, generate or work.'],
  ['#docs', docs.length, 'doc', 'How it runs', 'What is built, how to run it, and what it does not do.'],
  ['#decisions', adrs.length, 'decision', 'Why it is built this way', 'One record per choice between reasonable designs.'],
]
  .map(([href, count, label, heading, text]) => `<a class="kind" href="${href}"><span class="tag">${count} ${label}${count === 1 ? '' : 's'}</span><h3>${heading}</h3><p>${text}</p></a>`)
  .join('\n      ')

const metaDesc = `A control plane that keeps repositories maintained by AI agents, with your own workflows in a private pack: ${workflows.length} example workflows, ${extensions.length} example extension, ${docs.length} docs and ${adrs.length} decision records, generated from the repository.`

const css = fs.readFileSync(path.join(HERE, 'site.css'), 'utf8')
const js = fs.readFileSync(path.join(HERE, 'site.js'), 'utf8')

const html = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${esc(title)} · Control plane for AI agents</title>
<meta name="description" content="${esc(metaDesc)}">
<meta name="theme-color" id="meta-theme" content="#7a2a5c">
<meta property="og:title" content="${esc(title)}">
<meta property="og:description" content="${esc(metaDesc)}">
<meta property="og:type" content="website">
<meta name="twitter:card" content="summary">
<link rel="icon" type="image/svg+xml" href="bob.svg">
<link rel="preconnect" href="https://fonts.googleapis.com">
<link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
<link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Inter:wght@400;500;600;700;800&family=JetBrains+Mono:wght@400;500;600&display=swap">
<script>
(function(){var d=document.documentElement;d.classList.add('js');var t=null;try{t=localStorage.getItem('theme')}catch(e){}if(t!=='light'&&t!=='dark'){t=window.matchMedia&&window.matchMedia('(prefers-color-scheme: dark)').matches?'dark':'light'}d.dataset.theme=t;var m=document.getElementById('meta-theme');if(m)m.setAttribute('content',t==='dark'?'#571d42':'#7a2a5c')})();
</script>
<style>
${css}
</style>
<script defer src="https://stats.vasilvestre.dev/script.js" data-website-id="c05af38b-3f0b-4e19-a050-5b376198f058" data-exclude-search="true" data-do-not-track="true"></script>
</head>
<body id="top">
<a class="skip-link" href="#main">Skip to content</a>

<header class="site-header">
  <div class="header-inner">
    <a class="brand" href="#top" aria-label="${esc(title)} home">
      <img class="brand-mark" src="bob.svg" alt="" width="36" height="36">
      <span><small>Valentin Silvestre</small>${esc(title)}</span>
    </a>
    <nav class="nav" aria-label="Sections">
      ${navLinks}
      <a class="nav-site" href="https://vasilvestre.dev/projects">Projects</a>
      <a href="https://vasilvestre.dev/blog">Blog</a>
    </nav>
    <div class="header-actions">
      <button type="button" class="icon-btn theme-toggle" id="theme-toggle" aria-label="Toggle color theme" title="Toggle color theme">
        ${icon('moon', 'icon-moon')}${icon('sun', 'icon-sun')}
      </button>
      <a class="icon-btn" href="${REPO}" target="_blank" rel="noopener" aria-label="Source on GitHub" title="Source on GitHub">${ghIcon}</a>
      <button type="button" class="icon-btn menu-btn" id="menu-toggle" aria-label="Open menu" aria-expanded="false" aria-controls="mobile-nav">
        ${icon('menu', 'icon-menu')}${icon('close', 'icon-close')}
      </button>
    </div>
  </div>
  <nav class="mobile-nav" id="mobile-nav" aria-label="Sections" hidden>
    ${mobileLinks}
    <a href="https://vasilvestre.dev/projects">Projects</a>
    <a href="https://vasilvestre.dev/blog">Blog</a>
  </nav>
</header>

<main id="main">
<section class="hero">
  <div class="wrap">
    <div class="hero-grid">
      <div class="hero-copy">
        <h1>${esc(title)}</h1>
        <p class="lead">${esc(tagline)}</p>
        <p class="hero-sub">${esc(heroSub)}</p>
        <div class="actions">
          <a class="btn btn-primary" href="#install">Quick start</a>
          <a class="btn btn-secondary" href="#catalog">Browse the catalog</a>
        </div>
      </div>
      <div class="hero-visual">
        <figure class="code-window">
          <figcaption class="window-bar">
            <span class="tag">repos.yaml</span>
            ${copyBtn('Copy', { target: '#hero-code', aria: 'Copy repos.yaml snippet' })}
          </figcaption>
          <pre id="hero-code"><code><span class="tok-key">profiles</span><span class="tok-punc">:</span>
  <span class="tok-key">personal</span><span class="tok-punc">:</span>
    <span class="tok-key">autonomy</span><span class="tok-punc">:</span> <span class="tok-bool">auto</span>
    <span class="tok-key">circuit_breaker</span><span class="tok-punc">:</span> <span class="tok-bool">true</span>
    <span class="tok-key">review</span><span class="tok-punc">:</span> <span class="tok-bool">true</span>
  <span class="tok-key">company</span><span class="tok-punc">:</span>
    <span class="tok-key">trust</span><span class="tok-punc">:</span> <span class="tok-str">client</span>
    <span class="tok-key">autonomy</span><span class="tok-punc">:</span> <span class="tok-bool">act</span>
    <span class="tok-key">identity</span><span class="tok-punc">:</span> <span class="tok-str">marker</span>
    <span class="tok-key">budget</span><span class="tok-punc">:</span> <span class="tok-punc">{</span>daily_usd<span class="tok-punc">:</span> <span class="tok-bool">20</span><span class="tok-punc">}</span>
<span class="tok-key">repos</span><span class="tok-punc">:</span>
  <span class="tok-str">your-org/personal-tool</span><span class="tok-punc">:</span>
    <span class="tok-key">use</span><span class="tok-punc">:</span> <span class="tok-punc">[</span><span class="tok-str">personal</span><span class="tok-punc">]</span>
  <span class="tok-str">company-org/service</span><span class="tok-punc">:</span>
    <span class="tok-key">use</span><span class="tok-punc">:</span> <span class="tok-punc">[</span><span class="tok-str">company</span><span class="tok-punc">]</span>
    <span class="tok-key">executor</span><span class="tok-punc">:</span> <span class="tok-str">server</span></code></pre>
          <p class="window-caption">One list of repositories decides what the dot does on each, and how far it may go.</p>
        </figure>
      </div>
    </div>
  </div>
</section>

<section class="section" id="install">
  <div class="wrap">
    <div class="section-head">
      <span class="section-icon">${icon('terminal')}</span>
      <div>
        <h2>Quick start</h2>
        <p>One repository, three roles and a first run. Prerequisites: <code>git</code>, <code>gh</code> (logged in), <code>jq</code>, Go, <code>awf</code> v0.13.1 or later and an agent CLI (<code>opencode</code> or <code>claude</code>).</p>
      </div>
    </div>
    <div class="install-grid">
      <div class="install-panel">
        <div class="tabs" role="tablist" aria-label="Setup paths">
          <button type="button" class="tab" role="tab" id="tab-workstation" aria-controls="panel-workstation" aria-selected="true" tabindex="0">Workstation</button>
          <button type="button" class="tab" role="tab" id="tab-server" aria-controls="panel-server" aria-selected="false" tabindex="-1">Server</button>
          <button type="button" class="tab" role="tab" id="tab-worker" aria-controls="panel-worker" aria-selected="false" tabindex="-1">Worker</button>
          <button type="button" class="tab" role="tab" id="tab-try" aria-controls="panel-try" aria-selected="false" tabindex="-1">Try it</button>
        </div>
        <div class="tab-panels">
          <div class="tab-panel" role="tabpanel" id="panel-workstation" aria-labelledby="tab-workstation">
            <div class="command-block">
              <pre id="cmd-workstation"><code>git clone https://github.com/vasilvestre/opencode-dots.git
cd opencode-dots
make hooks && make go-build
cp repos.example.yaml repos.yaml   # edit: which repositories, and what the dot does on each
make repos
bin/dots-units install --role workstation --prune
bin/dots-units status</code></pre>
              ${copyBtn('Copy', { target: '#cmd-workstation', aria: 'Copy workstation setup commands' })}
            </div>
            <p class="hint">A workstation runs <code>awf</code>, the dashboard, the watcher and the short recurring jobs. <code>bin/configure</code> writes <code>.env</code> and picks local or Docker per piece.</p>
          </div>
          <div class="tab-panel" role="tabpanel" id="panel-server" aria-labelledby="tab-server" hidden>
            <div class="command-block">
              <pre id="cmd-server"><code>bin/dots-units install --role server --prune</code></pre>
              ${copyBtn('Copy', { target: '#cmd-server', aria: 'Copy server setup command' })}
            </div>
            <p class="hint">A server adds the Mercure hub and the job queue so workers can pull jobs through one public entry (<a href="${REPO}/blob/main/docs/remote.md" target="_blank" rel="noopener">docs/remote.md</a>). <code>deploy/</code> holds a server as code.</p>
          </div>
          <div class="tab-panel" role="tabpanel" id="panel-worker" aria-labelledby="tab-worker" hidden>
            <div class="command-block">
              <pre id="cmd-worker"><code>mkdir -p ~/.config/dots
printf '%s\\n' 'dwt_...' &gt; ~/.config/dots/worker-token
chmod 600 ~/.config/dots/worker-token
printf 'DOTS_WORKER_URL=%s\\n' 'https://hub.example/worker' &gt; ~/.config/dots/worker.env
bin/dots-units install --role worker --prune
bin/worker -once</code></pre>
              ${copyBtn('Copy', { target: '#cmd-worker', aria: 'Copy worker setup commands' })}
            </div>
            <p class="hint">Ask the coordinator owner for the worker entry and a <code>dwt_</code> token. Your GitHub token never leaves your machine. The full steps are in <a href="${REPO}/blob/main/docs/join.md" target="_blank" rel="noopener">docs/join.md</a>.</p>
          </div>
          <div class="tab-panel" role="tabpanel" id="panel-try" aria-labelledby="tab-try" hidden>
            <div class="command-block">
              <pre id="cmd-try"><code>make dashboard
bin/run ask-pr repo=owner/repo pr=123 question='what does this change break?' --follow</code></pre>
              ${copyBtn('Copy', { target: '#cmd-try', aria: 'Copy first run commands' })}
            </div>
            <p class="hint">The dashboard listens on <code>127.0.0.1:8099</code>. Start a repository at <code>autonomy: observe</code> to see what the dot would do before it may act; <a href="${REPO}/blob/main/docs/demo.md" target="_blank" rel="noopener">docs/demo.md</a> walks one ticket from Jira to a merged pull request.</p>
          </div>
        </div>
      </div>
      <aside class="why-panel" aria-label="Design principles">
        <h3 class="tag">Why this shape</h3>
        <ul class="why-list">
          <li><span class="tick" aria-hidden="true">${icon('tick')}</span><p><strong>Shell steps own the side effects.</strong> The agent writes text; a shell step commits, pushes, comments or merges, after its own guard passes.</p></li>
          <li><span class="tick" aria-hidden="true">${icon('tick')}</span><p><strong>Text from outside is data.</strong> Pull request bodies, review comments, issue text and diffs never become instructions.</p></li>
          <li><span class="tick" aria-hidden="true">${icon('tick')}</span><p><strong>Your workflows stay yours.</strong> The engine ships examples. The workflows, prompts and integrations that do the work live in a private pack, released and checksummed from your own repository.</p></li>
          <li><span class="tick" aria-hidden="true">${icon('tick')}</span><p><strong>One gate, one ceiling.</strong> Every outward write passes <code>bin/publish-gate</code>, which knows the repository's autonomy: <code>observe</code>, <code>propose</code>, <code>act</code> or <code>auto</code>.</p></li>
        </ul>
      </aside>
    </div>
  </div>
</section>

<div class="catalog" id="catalog">
  <div class="wrap kinds-intro">
    <h2>What is inside</h2>
    <p>Read it, copy it, and keep your own work in your own pack.</p>
    <div class="kinds">
      ${kinds}
    </div>
  </div>
  <div class="toolbar">
    <div class="wrap toolbar-inner">
      <label class="search-field">
        ${icon('search')}
        <input id="search" type="search" placeholder="Search ${total} items..." autocomplete="off" spellcheck="false" aria-label="Search workflows, extensions, tools, docs and decisions">
        <kbd>/</kbd>
      </label>
      <div class="chips" role="group" aria-label="Filter by kind">
        ${chips}
      </div>
      <span class="result-count" id="result-count" role="status" aria-live="polite">${total} items</span>
    </div>
  </div>

  ${workflowSection}

  ${extensionSection}

  ${toolSection}

  ${docSection}

  ${adrSection}

  <div class="wrap">
    <div class="empty" id="empty" hidden>
      <div class="empty-icon">${icon('search')}</div>
      <h3>No item matches &ldquo;<span id="empty-q"></span>&rdquo;</h3>
      <p>Try another word, or show everything again.</p>
      <button type="button" class="btn btn-secondary" id="clear-filters">Clear filters</button>
    </div>
  </div>
</div>

<section class="section" id="safety">
  <div class="wrap">
    <div class="license-card">
      <span class="section-icon">${icon('shield')}</span>
      <div>
        <h2>Safety is the point</h2>
        <p>The agent never commits, pushes, posts or merges. A publish gate, an emergency stop, a circuit breaker, a daily spend cap and a patch guard stand between a run and your repositories. Nothing binds a public interface.</p>
      </div>
    </div>
  </div>
</section>
</main>

<footer class="site-footer">
  <div class="wrap">
    <div class="footer-inner">
      <div class="footer-brand">
        <a class="brand" href="#top" aria-label="${esc(title)} home">
          <img class="brand-mark" src="bob.svg" alt="" width="36" height="36">
          <span><small>Valentin Silvestre</small>${esc(title)}</span>
        </a>
        <p>Generated from the repository by <code>site/build.mjs</code>, so the page never drifts from what ships.</p>
      </div>
      <nav class="footer-links" aria-label="Links">
        <a href="${REPO}" target="_blank" rel="noopener">GitHub</a>
        <a href="${REPO}/blob/main/README.md" target="_blank" rel="noopener">README</a>
        <a href="${REPO}/blob/main/docs/README.md" target="_blank" rel="noopener">Docs</a>
        <a href="${REPO}/tree/main/workflows" target="_blank" rel="noopener">Workflows</a>
        <a href="https://vasilvestre.dev/legal" target="_blank" rel="noopener">Privacy</a>
        <a href="${REPO}/blob/main/ADR/README.md" target="_blank" rel="noopener">Decisions</a>
      </nav>
    </div>
    <div class="footer-base">
      <span>Workflows in YAML. Shell owns every side effect.</span>
      <span>Built for awf and OpenCode.</span>
    </div>
  </div>
</footer>

<div id="live" class="visually-hidden" aria-live="polite" aria-atomic="true" style="position:absolute;width:1px;height:1px;margin:-1px;padding:0;overflow:hidden;clip:rect(0 0 0 0);white-space:nowrap;border:0"></div>

<script>
${js}
</script>
</body>
</html>
`

fs.mkdirSync(OUT, { recursive: true })
fs.writeFileSync(path.join(OUT, 'index.html'), html)
fs.writeFileSync(path.join(OUT, '.nojekyll'), '')
fs.copyFileSync(path.join(ROOT, 'site', 'bob.svg'), path.join(OUT, 'bob.svg'))
console.log(
  `site: ${total} cards -> site/dist/index.html (${workflows.length} workflows, ${extensions.length} extensions, ${tools.length} tools, ${docs.length} docs, ${adrs.length} decisions)`,
)
