import { RecordText } from '../RecordText/RecordText'
import React, { useLayoutEffect, useMemo, useRef, useState } from 'react'
import { syncDataLoaderFeature } from '@headless-tree/core'
import { useTree } from '@headless-tree/react'
import { defaultRangeExtractor, useVirtualizer } from '@tanstack/react-virtual'
import folder from '@iconify-icons/material-icon-theme/folder-base'
import openFolder from '@iconify-icons/material-icon-theme/folder-base-open'
import documentIcon from '@iconify-icons/material-icon-theme/document'
import go from '@iconify-icons/material-icon-theme/go'
import ts from '@iconify-icons/material-icon-theme/typescript'
import py from '@iconify-icons/material-icon-theme/python'
import cue from '@iconify-icons/material-icon-theme/cue'
import bazel from '@iconify-icons/material-icon-theme/bazel'
import yaml from '@iconify-icons/material-icon-theme/yaml'
import md from '@iconify-icons/material-icon-theme/markdown'
import docker from '@iconify-icons/material-icon-theme/docker'
import sh from '@iconify-icons/material-icon-theme/console'
import './FileTree.css'

export type TreeFile = {
  path: string
  change?: { status: 'Added' | 'Modified' | 'Deleted' | 'Renamed', added: number, deleted: number }
}

export type FileTreeProps = {
  /** The files, by path. The tree makes the folders from the paths, and `change` adds a status and line counts. */
  files: readonly TreeFile[]
  /** The tree's name for a screen reader. */
  label?: string
  /** The path of the selected file, for a caller that keeps the selection. */
  selectedPath?: string
  /** Runs with a file's path when a reader opens the file. */
  onSelect?: (path: string) => void
  /** Shows that the files are loading in place of the tree. */
  loading?: boolean
  /** The message to show in place of the tree. */
  error?: string
}

const icons = new Map(Object.entries({ go, ts, tsx: ts, py, cue, bazel, bzl: bazel, BUILD: bazel,
  yaml, yml: yaml, md, Dockerfile: docker, sh, bash: sh }))

function mask(icon: typeof go) {
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${icon.width ?? 16} ${icon.height ?? 16}">${icon.body}</svg>`
  return `url("data:image/svg+xml,${encodeURIComponent(svg)}") center / contain no-repeat`
}

type Entry = { path: string, name: string, children: string[], file?: TreeFile }

function indexFiles(files: readonly TreeFile[]) {
  const root: Entry = { path: '', name: '', children: [] }
  const entries = new Map([['', root]])
  for (const file of files) {
    let parent = root
    for (const name of file.path.split('/')) {
      const path = parent.path ? parent.path + '/' + name : name
      if (!entries.has(path)) {
        entries.set(path, { path, name, children: [] })
        parent.children.push(path)
      }
      parent = entries.get(path)!
    }
    parent.file = file
  }
  const expandedItems: string[] = []
  for (const node of entries.values()) {
    if (node === root || node.file) continue
    expandedItems.push(node.path)
    while (node.children.length === 1) {
      const child = entries.get(node.children[0])!
      if (child.file) break
      node.name += '/' + child.name
      node.children = child.children
      entries.delete(child.path)
    }
  }
  return { entries, expandedItems }
}

export function FileTree({ loading, error, label = 'Files', ...props }: FileTreeProps) {
  if (error) return <div className="file-tree" role="alert">{error}</div>
  if (loading || !props.files.length) return <div className="file-tree" role="status">
    {loading ? 'Loading files…' : 'No files to show.'}
  </div>
  // Reset the loader and expansion state when the path hierarchy changes.
  return <Rows key={JSON.stringify(props.files.map(file => file.path))} label={label} {...props} />
}

function Rows({ files, selectedPath, onSelect, label }: FileTreeProps) {
  const { entries, expandedItems } = useMemo(() => indexFiles(files), [files])
  const [localPath, setLocalPath] = useState<string>()
  const selected = selectedPath === undefined ? localPath : selectedPath
  const viewport = useRef<HTMLDivElement>(null)
  const prefix = useRef({ text: '', time: 0 })
  const tree = useTree<Entry>({
    rootItemId: '',
    initialState: { expandedItems, focusedItem: selected && entries.has(selected) ? selected : null },
    getItemName: item => item.getItemData().name,
    isItemFolder: item => !item.getItemData().file,
    dataLoader: {
      getItem: id => entries.get(id)!,
      getChildren: id => entries.get(id)!.children,
    },
    onPrimaryAction(item) {
      if (item.isFolder()) return
      setLocalPath(item.getId())
      onSelect?.(item.getId())
    },
    features: [syncDataLoaderFeature],
  })
  const items = tree.getItems()
  const focused = tree.getFocusedItem()
  const index = focused?.getItemMeta()?.index ?? 0
  const rows = useVirtualizer({
    count: items.length,
    getScrollElement: () => viewport.current,
    getItemKey: i => items[i].getId(),
    estimateSize: () => parseFloat(getComputedStyle(viewport.current!).fontSize) * 2,
    // Keep the tab stop mounted when a pointer scrolls past it.
    rangeExtractor: range => Array.from(new Set([...defaultRangeExtractor(range), index])).sort((a, b) => a - b),
  })

  useLayoutEffect(() => {
    if (!selectedPath || !entries.has(selectedPath)) return
    for (const path of expandedItems) {
      if (selectedPath.startsWith(path + '/')) tree.getItemInstance(path).expand()
    }
    const item = tree.getItemInstance(selectedPath)
    if (!viewport.current?.contains(document.activeElement)) item.setFocused()
    rows.scrollToIndex(item.getItemMeta().index, { align: 'auto' })
  }, [selectedPath])

  function navigate(event: React.KeyboardEvent) {
    if (event.ctrlKey || event.altKey || event.metaKey || event.nativeEvent.isComposing) return
    const key = event.key
    let next = index
    switch (key) {
      case 'Home': next = 0; break
      case 'End': next = items.length - 1; break
      case 'ArrowDown': next = Math.min(index + 1, items.length - 1); break
      case 'ArrowUp': next = Math.max(index - 1, 0); break
      case 'ArrowRight':
        if (focused.isExpanded()) next++
        else if (focused.isFolder()) focused.expand()
        break
      case 'ArrowLeft':
        if (focused.isExpanded()) focused.collapse()
        else if (focused.getItemMeta().level) next = focused.getParent()!.getItemMeta().index
        break
      case 'Enter':
      case ' ':
        if (!focused.isFolder()) focused.primaryAction()
        else if (focused.isExpanded()) focused.collapse()
        else focused.expand()
        break
      default: {
        if (key.length !== 1) return
        const time = performance.now()
        const text = (time - prefix.current.time < 650 ? prefix.current.text : '') + key.toLowerCase()
        prefix.current = { text, time }
        const start = index + Number(text.length === 1)
        for (let offset = 0; offset < items.length; offset++) {
          const i = (start + offset) % items.length
          if (items[i].getItemName().toLowerCase().startsWith(text)) {
            next = i
            break
          }
        }
      }
    }
    event.preventDefault()
    if (next === index) return
    items[next].setFocused()
    rows.scrollToIndex(next, { align: 'auto' })
    tree.updateDomFocus()
  }

  return <div className="file-tree" ref={viewport} tabIndex={-1}>
    <div {...tree.getContainerProps(label)} onKeyDown={navigate} style={{ height: rows.getTotalSize() }}>
      {rows.getVirtualItems().map(row => {
        const item = items[row.index]
        const { name, file } = item.getItemData()
        const change = file?.change
        const open = item.isExpanded()
        const icon = file ? icons.get(name.split('.').pop()!) ?? documentIcon : open ? openFolder : folder
        return <div {...item.getProps()} key={row.key} data-index={row.index}
          ref={element => { item.registerElement(element); rows.measureElement(element) }}
          onFocus={() => { if (!item.isFocused()) item.setFocused() }}
          aria-selected={file ? selected === file.path : undefined}
          aria-label={change ? `${name} ${change.status} +${change.added} −${change.deleted}` : name}
          style={{ top: row.start,
            paddingInlineStart: `min(28%, calc(${item.getItemMeta().level} * var(--afakt-space-12)))` }}>
          <span aria-hidden>{file ? '' : open ? '▾' : '▸'}</span>
          <i aria-hidden style={{ mask: mask(icon) }} />
          <span className="record-id">{name}</span>
          {change && ' '}
          {change && <small>{change.status}{' '}
            <b data-zero={!change.added}><RecordText>+{change.added}</RecordText></b>{' '}
            <b data-zero={!change.deleted}><RecordText>−{change.deleted}</RecordText></b>
          </small>}
        </div>
      })}
    </div>
  </div>
}
