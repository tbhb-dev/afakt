import React from 'react'
import type { Meta, StoryObj } from '@storybook/react-vite'
import { session, go, python, mixed, unknown, large } from '../_lib/fixtures/sb-c39-diff-syntax-highlighting'
import { ScreenShell } from '../_lib/screen-state'
import { reconnect, expandedPatch, retry, rename, binary, defaults } from '../_lib/fixtures/sb-c36-diff-viewer-component'
import { DiffViewer } from './diff-viewer'

const meta = {
  title: 'Components/Diff viewer',
  component: DiffViewer,
  parameters: { layout: 'fullscreen' },
  render: (args, context) => (
    <ScreenShell defaultCollapsed defaultCurrent="Pull requests" showHeading={false}>
      <div style={{ padding: 'var(--tbhbdev-space-16)', maxWidth: context.name === 'Phone' ? '24rem' : undefined }}>
        <DiffViewer {...args} />
      </div>
    </ScreenShell>
  ),
} satisfies Meta<typeof DiffViewer>
export default meta
type Story = StoryObj<typeof meta>

export const Typical: Story = { args: { patch: reconnect + session } }
export const Split: Story = { args: { patch: reconnect + defaults, initialView: 'Split' } }
export const Intraline: Story = { args: { patch: retry } }
export const CollapsedContext: Story = { args: { patch: reconnect, expandedPatch } }
export const Large: Story = { args: { patch: large } }
export const Rename: Story = { args: { patch: rename } }
export const Binary: Story = { args: { patch: binary } }
export const Empty: Story = { args: { patch: '' } }
export const Loading: Story = { args: { loading: true } }
export const Error: Story = { args: { error: 'Could not load changes. Reload the pull request to try again.' } }
export const Phone: Story = { args: { patch: python, initialView: 'Split' } }
export const KeyboardFocus: Story = {
  args: { patch: reconnect, expandedPatch },
  play: ({ canvasElement }) => canvasElement.querySelector<HTMLElement>('.dv-lines')?.focus(),
}
export const Go: Story = { args: { patch: go + retry } }
export const Python: Story = { args: { patch: python } }
export const MixedLanguages: Story = { name: 'Mixed languages', args: { patch: mixed } }
export const UnknownLanguage: Story = { name: 'Unknown language', args: { patch: unknown } }
