import { SessionState } from './session-states'
import { LiveSession } from './live-session'
import React from 'react'
import { SessionEdge } from './session-edges'
import { Intent } from './intent'

export default {
  title: 'Experiences/Intent/Screens/Session workspace',
  parameters: { layout: 'fullscreen' },
}

export const Typical = () => <Intent page="Session workspace" state="Typical" />
export const Busy = () => <Intent page="Session workspace" state="Busy" />
export const Empty = { name: 'Empty chat and Linked panel', render: () => <SessionState example="empty" /> }
export const Loading = { name: 'Linked panel loading', render: () => <SessionState example="loading" /> }
export const Error = { name: 'Linked record failed to load', render: () => <SessionState example="record" /> }
export const MessageFailedToSend = () => <SessionState example="send" />
export const StaleData = { name: 'Lost connection', render: () => <SessionState example="offline" /> }
export const PermissionDenied = () => (
  <Intent page="Session workspace" state="PermissionDenied" />
)
export const ReadOnly = () => (
  <Intent page="Session workspace" state="ReadOnly" />
)

export const NewSession = () => <SessionEdge example="fresh" />
export const AgentAsksForApprovalInChat = () => <SessionEdge example="approval" />
export const FeedStopped = () => <SessionEdge example="stopped" />
export const RecordAccessLost = () => <SessionEdge example="restricted" />
export const FailedRun = () => <SessionEdge example="failed" />
export const LongSession = () => <SessionEdge example="long" />

export const RunInProgress = () => <LiveSession example="running" />
export const SeveralRunsAtOnce = () => <LiveSession example="parallel" />
export const WaitingOnYou = () => <LiveSession example="waiting" />
export const RunEnds = () => <LiveSession example="ended" />
export const NewActivity = () => <LiveSession example="return" />
