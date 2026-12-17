import React from 'react'
import { FactoryIndexPattern } from './background-runs-and-sessions'

export default {
  title: 'Patterns/Background runs and sessions',
  parameters: { layout: 'fullscreen' },
}
export const FactoryIndex = () => <FactoryIndexPattern />

export const Running = () => <FactoryIndexPattern initialRun={0} />
export const Waiting = () => <FactoryIndexPattern initialRun={1} />
export const Queued = () => <FactoryIndexPattern initialRun={2} />
export const EndedComplete = () => <FactoryIndexPattern initialRun={3} />
export const Stopping = () => <FactoryIndexPattern initialRun={4} />
export const EndedFailed = () => <FactoryIndexPattern initialRun={5} />
export const EndedStopped = () => <FactoryIndexPattern initialRun={6} />
export const TelemetryUnknown = () => <FactoryIndexPattern initialRun={7} />
export const SessionBrief = () => <FactoryIndexPattern initialSession={0} />
export const RenewedDelegation = () => (
  <FactoryIndexPattern initialSession={0} delegation="Trace reader · renewed" />
)
export const RevokedDelegation = () => (
  <FactoryIndexPattern initialSession={0} delegation="Revoked" />
)
export const SessionFilter = () => <FactoryIndexPattern all={false} />
export const OutcomeFilter = () => (
  <FactoryIndexPattern initialOutcome="Unknown" />
)

export const NoMatchingRuns = () => (
  <FactoryIndexPattern all={false} initialOutcome="Unknown" />
)
