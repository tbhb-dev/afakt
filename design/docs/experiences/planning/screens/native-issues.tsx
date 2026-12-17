import { RecordText } from '@afakt/ui'
import React from 'react'
import { SbC46NativeIssueStatusFields as fields, SbC46NativeIssueStatusStatuses as statuses } from '@afakt/fixtures'
import { NativeScreens } from '../../shared/native-screens'
import { IssueList } from './issue-list'
import { IssueDetail } from './issue-detail'
import './native-issues.css'

export function NativeIssues({ detail, refused, failed, noMatches, allBlocked, phone, large }: {
  failed?: boolean
  noMatches?: boolean
  allBlocked?: boolean
  detail?: boolean
  refused?: boolean
  phone?: boolean
  large?: boolean
}) {
  return <NativeScreens layer="Planning" phone={phone} large={large}
    start={detail ? 'Issue detail' : 'Issue list'}
    screens={{
      'Issue list': {
        content: <><h1>Issue list</h1><IssueList allBlocked={allBlocked} initialStatus={noMatches ? 'Done' : 'All'} initialBlocked={noMatches ? 'Yes' : 'All'} /></>,
        inspector: <>
          <h2>GitHub statuses</h2>
          {statuses.map(status => <div key={status}>{status}</div>)}
          <p>Readiness describes whether work can start. Blocked by identifies issues that must finish first.</p>
        </>,
      },
      'Issue detail': {
        content: <IssueDetail failed={failed} scenario={refused ? 'early' : 'typical'} refused={refused} />,
        inspector: <>
          <h2><RecordText>SG-192</RecordText></h2>
          {Object.entries(fields).map(([label, value]) => <div key={label}>
            <div className="eyebrow">{label}</div>{value}
          </div>)}
        </>,
      },
    }} />
}
