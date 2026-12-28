import React from 'react'
import { expect } from 'storybook/test'
import { Chat } from '@afakt/fixtures'
import { Message } from './Conversation'

export default {
  tags: ['experimental'],
  title: 'Components/Conversation',
  parameters: { layout: 'fullscreen' },
}
export const LiveReply = () => <Chat />
export const UncertainSend = () => <Chat lost />
export const NoResume = () => <Chat resume={false} />
export const TerminalCalls = () => <Chat terminal />
export const MessageSpeaker = {
  tags: ['test-case'],
  render: () => <Message speaker="Alex">Ready</Message>,
  play: ({ canvasElement }: { canvasElement: HTMLElement }) => {
    expect(canvasElement.textContent).toContain('Alex · Ready')
  },
}
