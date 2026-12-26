import React, { useState } from 'react'
import { expect, within } from 'storybook/test'
import { ScreenShell } from '@afakt/fixtures'
import '../Disabled/Disabled.css'
import { SbC37FileTreeComponentChanges as changes, SbC37FileTreeComponentCompacted as compacted, SbC37FileTreeComponentDeep as deep, SbC37FileTreeComponentRepository as repository, SbC37FileTreeComponentTypes as types } from '@afakt/fixtures'
import { Button } from '../Button/Button'
import { FileTree, type FileTreeProps } from './FileTree'

export default { tags: ['experimental'], title: 'Components/File tree', component: FileTree, parameters: { layout: 'fullscreen' } }

function Example({ phone, sync, ...props }: FileTreeProps & { phone?: boolean, sync?: boolean }) {
  const [path, select] = useState(props.files[0]?.path)
  const next = (props.files.findIndex(file => file.path === path) + 1) % props.files.length
  return <ScreenShell defaultCollapsed defaultCurrent="Pull requests" showHeading={false}>
    <article className="file-tree-demo" data-phone={phone}>
      <h2>{props.label ?? 'Files'} {!!props.files.length && <b>{props.files.length.toLocaleString('en-US')}</b>}</h2>
      <FileTree {...props} selectedPath={path} onSelect={select} />
      {sync && <section>
        <h2>Selected file</h2>
        <code aria-live="polite">{path}</code>
        <Button onClick={() => select(props.files[next].path)}>Next file</Button>
      </section>}
    </article>
  </ScreenShell>
}

export const PRChanges = { name: 'PR changes', render: () => <Example label="Changed files" files={changes} /> }
export const Repository = { name: 'Repository (2,000 files)', render: () => <Example label="Repository" files={repository} /> }
export const DeepNesting = () => <Example files={deep} />
export const CompactedFolders = () => <Example files={compacted} />
export const SelectionSynced = () => <Example files={changes} sync />
export const ManyFileTypes = () => <Example files={types} />
export const Empty = {
  render: () => <Example files={[]} />,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const example = within(canvasElement).getByRole('article')
    await expect(within(example).getByRole('status').textContent).toBe('No files to show.')
  },
}
export const Loading = () => <Example files={[]} loading />
export const Error = () => <Example files={[]} error="Couldn’t load files. Check your connection and reload." />
export const Phone = () => <Example files={changes} phone />
export const KeyboardFocus = {
  render: () => <Example files={changes} />,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    canvasElement.querySelector<HTMLElement>('[role=treeitem]')?.focus()
  },
}
