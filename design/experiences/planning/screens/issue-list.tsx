import { RecordText } from '../../../_lib/record-text'
import { blockedIssues } from '../../../_lib/fixtures/sb-c49-empty-and-error-states-new-screens'
import React from 'react'
import { Time } from '../../../_lib/time'
import { issues, statuses } from '../../../_lib/fixtures/sb-c46-native-issue-status'
import { Select } from '../../../components/select'
import { Dialog } from '../../../components/dialog'
import { Button } from '../../../components/button'
import './issue-list.css'

function Rows({ records }: { records: typeof issues }) {
  return (
    <table className="issues" aria-label="Issues">
      <thead>
        <tr>
          {['Issue', 'Status', 'Readiness', 'Verification', 'Blocked by', 'Assignee', 'Updated'].map(
            (h) => (
              <th className="tbhbdev-label" key={h}>{h}</th>
            ),
          )}
        </tr>
      </thead>
      <tbody>
        {records.map((i) => (
          <tr key={i.id}>
            <td>
              <Dialog
                trigger={
                  <Button className="issue-title">
                    <small className="mono">{i.id}</small>
                    {i.title}
                  </Button>
                }
                title={i.title}
                description={[i.id, i.verification ? 'Defect' : 'Task', i.assignee].join(' · ')}
              >
                <p>
                  Status {i.status} · Readiness {i.readiness}
                  {i.verification && ' · Verification ' + i.verification}
                  {i.duplicateOf && ' · Duplicate of ' + i.duplicateOf}
                  {' · Blocked by '}<RecordText>{i.blockedBy.join(', ') || 'none'}</RecordText> · Updated <Time iso={i.updated} />
                </p>
              </Dialog>
            </td>
            <td data-label="Status">{i.status}</td>
            <td data-label="Readiness">{i.readiness}</td>
            <td data-label="Verification">{i.verification ?? 'N/A'}</td>
            <td data-label="Blocked by"><RecordText>{i.blockedBy.join(', ') || 'None'}</RecordText></td>
            <td data-label="Assignee">{i.assignee}</td>
            <td data-label="Updated" className="mono muted"><Time iso={i.updated} /></td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}
export function IssueList({ initialStatus = 'All', initialBlocked = 'All', allBlocked = false }) {
  const [status, setStatus] = React.useState(initialStatus)
  const [readiness, setReadiness] = React.useState('All')
  const [blocked, setBlocked] = React.useState(initialBlocked)
  const records = (allBlocked ? blockedIssues : issues).filter(i =>
    (status === 'All' || status === i.status) &&
    (readiness === 'All' || readiness === i.readiness) &&
    (blocked === 'All' || (blocked === 'Yes') === Boolean(i.blockedBy.length)))
  return (
    <>
      {allBlocked && <p role="status">Dependencies block all issues in this list. Review the issues in Blocked by before starting work.</p>}
      <div className="issue-filters">
        <div>Status<Select label="Status" options={['All', ...statuses]} value={status} onValueChange={setStatus} /></div>
        <div>Readiness<Select label="Readiness" options={['All', 'Unassessed', 'Needs review', 'Ready']} value={readiness} onValueChange={setReadiness} /></div>
        <div>Blocked<Select label="Blocked" options={['All', 'Yes', 'No']} value={blocked} onValueChange={setBlocked} /></div>
      </div>
      {records.length ? <Rows records={records} /> : <p role="status">No issues match these filters.</p>}
    </>
  )
}
