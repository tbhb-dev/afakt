import { citation, delivery, recovery, session, trend, type Flow } from './sb-c17-journeys'

const access = citation.Replacement

export const morning: Flow = {
  Inbox: {
    blocked: undefined,
    record: 'Planning / Inbox', actor: 'Ada Chen', title: 'Inbox', state: 'Decision', status: 'Needs a reply',
    fields: { Received: '2026-12-14T14:12Z', 'Planner agent': session.Question.title, Session: 'Client reconnect' },
    actions: { 'Open agent question': 'Question' },
  },
  ...session,
  Reply: { ...session.Reply, actions: { 'Review board access': 'ReviewAccess' } },
  ReviewAccess: {
    ...access, state: 'Decision', status: 'Awaiting approval',
    fields: { Scope: access.fields.Scope, Proposal: session.Answer.fields.Answer },
    actions: { 'Approve decision': 'Approved' },
  },
  Approved: {
    ...access, actor: 'Ada Chen', status: 'Approved',
    fields: { ...access.fields, Approved: '2026-12-14T14:26Z' },
    actions: { 'Open queue starvation alarm': 'Active' },
  },
  ...recovery,
  Active: { ...recovery.Active, actions: { Acknowledge: 'Acknowledged' } },
  Incident: { ...recovery.Incident, actions: { 'Check recovery procedure': 'Problem' } },
  History: { ...recovery.History, actions: { 'Check flow measures': 'Measures' } },
  Measures: {
    ...trend.Baseline, record: 'Insights / Flow measures', title: 'West release queue', status: 'Draining normally',
    fields: { Sample: '2026-12-14T15:20Z', 'Jobs waiting': 0, 'Jobs completed since rollback': 18,
      'Median queue time': '24 s · down from 6 min during the incident' },
    actions: { 'Read Client 3.2.1 release': 'Release' },
  },
  Release: {
    ...delivery.Published, title: 'Client 3.2.1',
    fields: { Reconnect: session.Answer.fields.Answer, ...delivery.Published.fields },
    actions: { 'Check live results': 'Live' },
  },
  Live: { ...delivery.Live, actions: { 'Read the client standard': 'Standard' } },
  Standard: { ...citation.Return, fields: { ...citation.Return.fields, Citation: access.record } },
}
