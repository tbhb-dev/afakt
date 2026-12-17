import { SbC32PatternStatesBDraftComment as draftComment } from '@afakt/fixtures'
import React from 'react'
import { InstrumentStack as Stack } from '../InstrumentStack/InstrumentStack'
import { LinkedRecordsPattern } from '@afakt/fixtures'

export default {
  title: 'Patterns/Session workspace',
  parameters: { layout: 'fullscreen' },
}
export const LinkedRecords = () => <LinkedRecordsPattern />

export const InstrumentStack = {
  globals: { theme: 'cockpit' },
  render: () => <LinkedRecordsPattern example="Stack" />,
}

export const EmptyInstrumentStack = {
  globals: { theme: 'cockpit' },
  render: () => <Stack items={[]} alarm={false} stale={false} inspect={() => {}} />,
}

export const Collapsed = () => (
  <LinkedRecordsPattern example="Collapsed" initialDraft={draftComment}  />
)
export const Groups = () => (
  <LinkedRecordsPattern example="Groups" initialDraft={draftComment}  />
)
export const IssueDetail = () => (
  <LinkedRecordsPattern example="IssueDetail" initialDraft={draftComment} initialRecord={0} />
)
export const RelatedRun = () => (
  <LinkedRecordsPattern example="RelatedRun" initialDraft={draftComment} initialRecord={2} />
)
export const FullPage = () => (
  <LinkedRecordsPattern example="FullPage" initialDraft={draftComment} initialRecord={1} />
)
export const FeedStopped = () => (
  <LinkedRecordsPattern example="FeedStopped" initialDraft={draftComment} initialRecord={0} />
)
export const AccessLost = () => (
  <LinkedRecordsPattern example="AccessLost" initialDraft={draftComment}  />
)
export const NewRevision = () => (
  <LinkedRecordsPattern example="NewRevision" initialDraft={draftComment} initialRecord={0} />
)
export const Unlinked = () => (
  <LinkedRecordsPattern example="Unlinked" initialDraft={draftComment}  />
)
export const Alarm = () => (
  <LinkedRecordsPattern example="Alarm" initialDraft={draftComment} busy />
)
export const IncidentDetail = () => (
  <LinkedRecordsPattern example="IncidentDetail" initialDraft={draftComment} busy initialRecord={5} />
)
export const ReadOnly = () => (
  <LinkedRecordsPattern example="ReadOnly" initialDraft={draftComment} locked />
)

export const LinkedPlan = () => (
  <LinkedRecordsPattern example="LinkedPlan" initialRecord={7} />
)
export const Artifact = () => (
  <LinkedRecordsPattern example="Artifact" initialRecord={3} />
)
export const Release = () => (
  <LinkedRecordsPattern example="Release" initialRecord={4} />
)
export const Change = () => (
  <LinkedRecordsPattern example="Change" initialRecord={6} />
)
export const CollapsedAlarm = () => (
  <LinkedRecordsPattern example="CollapsedAlarm" busy initialDraft={draftComment} />
)
