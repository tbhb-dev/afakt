import React, { useEffect, useState } from 'react'
import type { Meta, StoryObj } from '@storybook/react-vite'
import { ScreenShell } from '../_lib/screen-state'
import { ansi, build, failures, testLine } from '../_lib/fixtures/sb-c40-log-viewer'
import { LogViewer } from './log-viewer'

const meta = {
  title: 'Components/Log viewer',
  component: LogViewer,
  parameters: { layout: 'fullscreen' },
  decorators: [Story => <ScreenShell defaultCollapsed defaultCurrent="Background runs and sessions" showHeading={false}><Story /></ScreenShell>],
} satisfies Meta<typeof LogViewer>
export default meta
type Story = StoryObj<typeof meta>

export const Typical: Story = { args: { lines: build } }

function Stream() {
  const [lines, setLines] = useState(() => Array.from({ length: 24 }, (_, i) => testLine(i)))
  useEffect(() => {
    const timer = setInterval(() => setLines(previous => [...previous, testLine(previous.length)]), 900)
    return () => clearInterval(timer)
  }, [])
  return <LogViewer lines={lines} initialFollow />
}

export const Streaming: Story = { args: { lines: [] }, render: () => <Stream /> }
export const Large: Story = {
  args: { lines: [] },
  render: () => {
    const [lines] = React.useState(() => Array.from({ length: 100_000 }, (_, i) => testLine(i)))
    return <LogViewer lines={lines} />
  },
}
export const ANSIColors: Story = { name: 'ANSI colors', args: { lines: ansi } }
export const Search: Story = { args: { lines: build, initialSearch: 'web:' } }
export const ErrorLines: Story = { args: { lines: failures } }
export const Empty: Story = { args: { lines: [] } }
export const Loading: Story = { args: { lines: [], loading: true } }
export const Error: Story = { args: { lines: [], error: 'Could not read the build log. Reload the run to try again.' } }
export const Phone: Story = { args: { lines: build }, decorators: [Story => <div style={{ maxWidth: '42ch' }}><Story /></div>] }
export const KeyboardFocus: Story = {
  args: { lines: build },
  play: ({ canvasElement }) => canvasElement.querySelector<HTMLInputElement>('.lv input')?.focus(),
}
