import React, { useLayoutEffect, useMemo, useRef, useState } from 'react'
import { html, parse } from 'diff2html'
import type { DiffFile } from 'diff2html/lib-esm/types'
import { highlight } from '../DiffSyntax/DiffSyntax'
import { Button } from '../Button/Button'
import { ToggleGroup } from '../ToggleGroup/ToggleGroup'
import '../Disabled/Disabled.css'
import './DiffViewer.css'

type LinesProps = { file: DiffFile; split: boolean; path: string }

function Chunk({ file, split, path, first }: LinesProps & { first: boolean }) {
  const root = useRef<HTMLDivElement>(null)
  const [visible, setVisible] = useState(first)
  useLayoutEffect(() => {
    if (visible) return
    const observer = new IntersectionObserver(([entry]) => {
      if (entry.isIntersecting) setVisible(true)
    }, { root: root.current!.parentElement, rootMargin: '50% 0%' })
    observer.observe(root.current!)
    return () => observer.disconnect()
  }, [visible])
  useLayoutEffect(() => {
    if (!visible) return
    const target = root.current!
    target.innerHTML = html([file], {
      drawFileList: false,
      outputFormat: split ? 'side-by-side' : 'line-by-line',
      matching: 'words', diffStyle: 'word',
    })
    for (const prefix of target.querySelectorAll('.d2h-code-line-prefix')) {
      const sign = prefix.textContent?.trim()
      if (!sign) {
        prefix.textContent = ''
        continue
      }
      const label = document.createElement('span')
      label.className = 'dv-spoken'
      label.textContent = sign === '+' ? 'Added ' : 'Removed '
      prefix.prepend(label)
    }
    const controller = new AbortController()
    void highlight(target, path, controller.signal)
    return () => controller.abort()
  }, [file, split, path, visible])
  return <div ref={root} style={visible ? undefined : { height: file.blocks[0].lines.length + 'lh' }} />
}

function Lines({ file, split, path }: LinesProps) {
  const chunks = useMemo(() => file.blocks.flatMap(block => {
    const parts: DiffFile[] = []
    for (let start = 0; start < block.lines.length;) {
      let end = Math.min(start + 80, block.lines.length)
      // Keep a replacement pair together at a page boundary.
      if (block.lines[end - 1].type === 'delete' && block.lines[end]?.type === 'insert') end++
      parts.push({ ...file, blocks: [{ ...block, header: start ? '' : block.header, lines: block.lines.slice(start, end) }] })
      start = end
    }
    return parts
  }), [file])
  return <div className="dv-lines" role="region" aria-label={path} tabIndex={0}>
    {chunks.map((chunk, i) => <Chunk key={i} file={chunk} path={path} split={split} first={!i} />)}
  </div>
}

type Props = {
  /** The changes, in Git's unified diff format. */
  patch?: string
  /** The same changes with their unchanged lines. It adds a button that shows them. */
  expandedPatch?: string
  /** The layout to start with. A narrow viewer always uses `Unified`. */
  initialView?: 'Unified' | 'Split'
  /** Shows that the changes are loading in place of the diff. */
  loading?: boolean
  /** The message to show in place of the diff. */
  error?: string
}

export function DiffViewer({ patch = '', expandedPatch, initialView = 'Unified', loading, error }: Props) {
  const root = useRef<HTMLDivElement>(null)
  const [compact, setCompact] = useState(true)
  const [view, setView] = useState<string>(initialView)
  const [expanded, setExpanded] = useState(false)
  const source = expanded && expandedPatch ? expandedPatch : patch
  const files = useMemo(() => parse(source), [source])
  useLayoutEffect(() => {
    const observer = new ResizeObserver(([entry]) => {
      setCompact(entry.contentRect.width < 40 * parseFloat(getComputedStyle(document.documentElement).fontSize))
    })
    observer.observe(root.current!)
    return () => observer.disconnect()
  }, [])

  const message = error || (loading ? 'Loading changes…' : !files.length ? 'No changes.' : null)
  const hasLines = files.some(file => !file.isBinary && file.blocks.length)
  return <div className="dv" ref={root}>
    {message ? <div role={error ? 'alert' : 'status'}>{message}</div> : <>
      {hasLines && (!compact || expandedPatch) && <div className="dv-tools">
        {!compact && <ToggleGroup type="single" aria-label="Diff layout" options={['Unified', 'Split']}
          value={view} onValueChange={value => value && setView(value)} />}
        {expandedPatch && <Button type="button" aria-expanded={expanded} onClick={() => setExpanded(!expanded)}>
          {expanded ? 'Collapse context' : 'Show unchanged lines'}
        </Button>}
      </div>}
      {files.map(file => {
        const path = file.newName === '/dev/null' ? file.oldName : file.newName
        const status = file.isBinary ? 'Binary' : file.isRename ? 'Renamed' :
          file.isNew ? 'Added' : file.isDeleted ? 'Deleted' : 'Modified'
        const size = file.blocks.reduce((total, block) => total + block.lines.length, 0)
        return <div className="dv-file" key={path}>
          <div className="dv-header">
            <span className="afakt-label">{status}</span>
            <strong>{file.isRename && file.oldName + ' → '}{path}</strong>
            <span className="dv-counts">
              Added <span data-zero={!file.addedLines}>{file.addedLines}</span>
              Removed <span data-zero={!file.deletedLines}>{file.deletedLines}</span>
            </span>
          </div>
          {file.isBinary ? <div className="dv-note">Binary content has no line comparison.</div> :
            size > 0 && <Lines file={file} path={path} split={!compact && view === 'Split'} />}
        </div>
      })}
    </>}
  </div>
}
