import { createHighlighterCore, type ThemedToken } from 'shiki/core'
import { createJavaScriptRegexEngine } from 'shiki/engine/javascript'

export const grammars = {
  typescript: () => import('shiki/langs/typescript.mjs'),
  tsx: () => import('shiki/langs/tsx.mjs'),
  go: () => import('shiki/langs/go.mjs'),
  python: () => import('shiki/langs/python.mjs'),
  shellscript: () => import('shiki/langs/shellscript.mjs'),
  yaml: () => import('shiki/langs/yaml.mjs'),
  json: () => import('shiki/langs/json.mjs'),
  cue: () => import('shiki/langs/cue.mjs'),
  markdown: () => import('shiki/langs/markdown.mjs'),
  sql: () => import('shiki/langs/sql.mjs'),
  docker: () => import('shiki/langs/dockerfile.mjs'),
  // Starlark shares Python's lexical syntax and adds build declarations.
  starlark: async () => {
    const python = await import('shiki/langs/python.mjs')
    return [...python.default, {
      name: 'starlark', scopeName: 'source.starlark', repository: {},
      patterns: [
        { match: String.raw`\b(load|rule|provider|aspect|select|depset|struct|glob)\b(?=\s*\()`, name: 'support.function' },
        { include: 'source.python' },
      ],
    }]
  },
}

type Language = keyof typeof grammars
const extensions = new Map<string, Language>([
  ['ts', 'typescript'], ['tsx', 'tsx'], ['go', 'go'], ['py', 'python'],
  ['sh', 'shellscript'], ['bash', 'shellscript'], ['yaml', 'yaml'], ['yml', 'yaml'],
  ['json', 'json'], ['cue', 'cue'], ['md', 'markdown'], ['markdown', 'markdown'],
  ['sql', 'sql'], ['bzl', 'starlark'], ['star', 'starlark'], ['starlark', 'starlark'],
  ['dockerfile', 'docker'],
])

function createSyntax() {
  return createHighlighterCore({
    engine: createJavaScriptRegexEngine(),
    themes: [{
      name: 'afakt', type: 'dark', fg: 'var(--afakt-color-fg-default)', bg: 'var(--afakt-color-surface-level-1)',
      settings: [
        { scope: ['keyword', 'storage', 'entity.name.tag'], settings: { foreground: 'var(--afakt-color-syntax-keyword)' } },
        { scope: ['string', 'markup.inline.raw'], settings: { foreground: 'var(--afakt-color-syntax-string)' } },
        { scope: ['constant', 'entity.name.type', 'support.type'], settings: { foreground: 'var(--afakt-color-syntax-number)' } },
        { scope: ['entity.name.function', 'support.function', 'markup.heading'], settings: { foreground: 'var(--afakt-color-syntax-function)' } },
        { scope: 'comment', settings: { foreground: 'var(--afakt-color-syntax-comment)' } },
      ],
    }],
  })
}

let syntax: ReturnType<typeof createSyntax> | undefined
const loading = new Map<Language, Promise<void>>()

// Split tokens at ins/del boundaries without replacing the edit elements.
function paint(line: Element, tokens: ThemedToken[]) {
  const walker = document.createTreeWalker(line, NodeFilter.SHOW_TEXT)
  const nodes: Node[] = []
  while (walker.nextNode()) nodes.push(walker.currentNode)
  let index = 0
  let used = 0
  for (const node of nodes) {
    const fragment = document.createDocumentFragment()
    let remaining = node.textContent!.length
    let token: ThemedToken | undefined
    while (remaining && (token = tokens[index])) {
      const { content, color } = token
      const part = content.slice(used, used + remaining)
      if (color && color !== 'var(--afakt-color-fg-default)') {
        const span = document.createElement('span')
        span.style.color = color
        span.textContent = part
        fragment.append(span)
      } else fragment.append(part)
      remaining -= part.length
      used += part.length
      if (used === content.length) {
        index++
        used = 0
      }
    }
    node.parentNode!.replaceChild(fragment, node)
  }
}

export async function highlight(target: HTMLElement, path: string, signal: AbortSignal) {
  const name = path.split('/').pop()!
  const lang = /^(BUILD|WORKSPACE|MODULE)(\.bazel)?$/.test(name) ? 'starlark'
    : /^Dockerfile(\.|$)/i.test(name) ? 'docker'
    : extensions.get(name.match(/\.([^.]+)$/)?.[1]?.toLowerCase() ?? '')
  if (!lang) return
  const highlighter = await (syntax ??= createSyntax())
  if (!loading.has(lang)) loading.set(lang, highlighter.loadLanguage(grammars[lang]()))
  await loading.get(lang)
  if (signal.aborted) return

  // Keep multiline strings and comments independent across the two revisions.
  for (const table of target.querySelectorAll('tbody')) {
    const lines = Array.from(table.querySelectorAll('.d2h-code-line-ctn'))
    for (const old of [false, true]) {
      const side = lines.filter(line => !line.closest(old ? '.d2h-ins' : '.d2h-del'))
      if (!side.length || (old && !side.some(line => line.closest('.d2h-del')))) continue
      const tokens = highlighter.codeToTokensBase(side.map(line => line.textContent).join('\n'), { lang, theme: 'afakt' })
      side.forEach((line, i) => {
        if (!old || line.closest('.d2h-del')) paint(line, tokens[i] ?? [])
      })
    }
  }
}
