import React from 'react'
import { Chat } from '@afakt/fixtures'

export default {
  title: 'Patterns/Conversation',
  parameters: { layout: 'fullscreen' },
}
export const LiveReply = () => <Chat />
export const UncertainSend = () => <Chat lost />
export const NoResume = () => <Chat resume={false} />
export const TerminalCalls = () => <Chat terminal />
