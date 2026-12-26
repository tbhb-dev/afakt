import React from 'react'
import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, within } from 'storybook/test'
import { SbC39DiffSyntaxHighlightingSession as session, SbC39DiffSyntaxHighlightingGo as go, SbC39DiffSyntaxHighlightingPython as python, SbC39DiffSyntaxHighlightingMixed as mixed, SbC39DiffSyntaxHighlightingUnknown as unknown, SbC39DiffSyntaxHighlightingLarge as large } from '@afakt/fixtures'
import { ScreenShell } from '@afakt/fixtures'
import { SbC36DiffViewerComponentReconnect as reconnect, SbC36DiffViewerComponentExpandedPatch as expandedPatch, SbC36DiffViewerComponentRetry as retry, SbC36DiffViewerComponentRename as rename, SbC36DiffViewerComponentBinary as binary, SbC36DiffViewerComponentDefaults as defaults } from '@afakt/fixtures'
import { DiffViewer } from './DiffViewer'

const meta: Meta<typeof DiffViewer> = {
  tags: ['experimental'],
  title: 'Components/Diff viewer',
  component: DiffViewer,
  parameters: { layout: 'fullscreen' },
  render: (args, context) => (
    <ScreenShell defaultCollapsed defaultCurrent="Pull requests" showHeading={false}>
      <div style={{ padding: 'var(--afakt-space-16)', maxWidth: context.name === 'Phone' ? 'var(--afakt-layout-width-phone-diff)' : undefined }}>
        <DiffViewer {...args} />
      </div>
    </ScreenShell>
  ),
}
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
export const Error: Story = {
  args: { error: 'Could not load changes. Reload the pull request to try again.' },
  play: async ({ args, canvasElement }) => {
    await expect(within(canvasElement).getByRole('alert').textContent).toBe(args.error)
  },
}
export const Phone: Story = { args: { patch: python, initialView: 'Split' } }
export const KeyboardFocus: Story = {
  args: { patch: reconnect, expandedPatch },
  play: ({ canvasElement }) => canvasElement.querySelector<HTMLElement>('.dv-lines')?.focus(),
}
export const Go: Story = { args: { patch: go + retry } }
export const Python: Story = { args: { patch: python } }
export const MixedLanguages: Story = { name: 'Mixed languages', args: { patch: mixed } }
export const UnknownLanguage: Story = { name: 'Unknown language', args: { patch: unknown } }
