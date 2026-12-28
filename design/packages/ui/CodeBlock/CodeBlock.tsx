import React, { useEffect, useState } from 'react'
import { editorDark, editorLight } from '@afakt/tokens'
import { createHighlighterCore } from 'shiki/core'
import { createJavaScriptRegexEngine } from 'shiki/engine/javascript'
import { Button } from '../Button/Button'
import { grammars } from '../DiffSyntax/DiffSyntax'
import './CodeBlock.css'

type Language = keyof typeof grammars

function createSyntax() {
  return createHighlighterCore({
    engine: createJavaScriptRegexEngine(),
    themes: [{ ...editorLight, type: 'light' }, { ...editorDark, type: 'dark' }],
  })
}

let syntax: ReturnType<typeof createSyntax> | undefined

async function highlight(code: string, lang: Language) {
  const highlighter = await (syntax ??= createSyntax())
  await highlighter.loadLanguage(grammars[lang]())
  return highlighter.codeToTokensWithThemes(code, {
    lang, themes: { light: editorLight.name, dark: editorDark.name },
  })
}

export function CodeBlock({ code, language }: {
  /** The code to show and copy. */
  code: string
  /** The grammar that colors the code. Shell code uses `shellscript`, and a Dockerfile uses `docker`. Any other name, or none, shows plain text. */
  language?: Language
}) {
  const [result, setResult] = useState<{ code: string; language: Language; lines: Awaited<ReturnType<typeof highlight>> }>()
  const [status, setStatus] = useState('Copy')

  useEffect(() => {
    let active = true
    if (language) {
      highlight(code, language).then(lines => {
        if (active) setResult({ code, language, lines })
      }).catch(() => {
        // Keep the original text readable if the grammar chunk fails to load.
      })
    }
    return () => { active = false }
  }, [code, language])

  async function copy() {
    try {
      await navigator.clipboard.writeText(code)
      setStatus('Copied')
    } catch {
      setStatus('Copy failed')
    }
  }

  const lines = result?.code === code && result.language === language && result.lines
  return (
    <div className="afakt-code-block">
      <Button type="button" onClick={copy} onBlur={() => setStatus('Copy')}>
        <span aria-live="polite">{status}</span>
      </Button>
      <pre tabIndex={0}><code>{lines ? lines.map((line, i) => (
        <React.Fragment key={i}>
          {i > 0 && '\n'}
          {line.map(({ content, variants: { light, dark } }, j) => (
            <span key={j} style={{ color: `light-dark(${light?.color}, ${dark?.color})` }}>{content}</span>
          ))}
        </React.Fragment>
      )) : code}</code></pre>
    </div>
  )
}
