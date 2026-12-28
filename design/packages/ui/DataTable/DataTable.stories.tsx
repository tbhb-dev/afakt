import { FixturesIssues, TimesSample, SbC24ComponentGapsBacklog, interaction } from '@afakt/fixtures'
import { expect, userEvent, within } from 'storybook/test'
import React from 'react'
import { DataTable } from './DataTable'
import { Time } from '../Time/Time'

export default { tags: ['experimental'], title: 'Components/Records/Data table', id: 'components-data-table', component: DataTable }

const deadlines = [TimesSample.firstDue, TimesSample.secondDue, TimesSample.due, TimesSample.fourthDue]
const issues = (records: typeof FixturesIssues) => records.map((issue, index) => ({
  ...issue, wait: [8, 52, 144, 195][index % 4], deadline: deadlines[index % 4],
}))
type Issue = ReturnType<typeof issues>[number]
const queue = issues(FixturesIssues)
const columns = [
  { id: 'id', label: 'Item', width: 110, value: (row: Issue) => row.id },
  { id: 'wait', label: 'Wait (min)', width: 120, value: (row: Issue) => row.wait },
  { id: 'title', label: 'Title', width: 360, value: (row: Issue) => row.title },
  { id: 'owner', label: 'Owner', width: 180, value: (row: Issue) => row.assignee },
  { id: 'deadline', label: 'Deadline', width: 240, value: (row: Issue) => row.deadline,
    render: (row: Issue) => <Time iso={row.deadline} /> },
  { id: 'state', label: 'Readiness', width: 200, value: (row: Issue) => row.readiness },
]
function Queue({ records = queue, stale = false } = {}) {
  return <div className="designed">
    <DataTable label="issues" records={records} columns={columns} snapshot={TimesSample.snapshot} stale={stale} />
  </div>
}

export const Default = () => <Queue />
export const Stale = () => <Queue stale />
export const Empty = {
  render: () => <Queue records={[]} />,
  play: async ({ canvasElement }: Context) => {
    await expect(within(canvasElement).getByRole('status')).toHaveTextContent('No matching issues')
  },
}
export const LongText = () => <Queue records={issues(SbC24ComponentGapsBacklog)} />
type Context = { canvasElement: HTMLElement }
export const Sortable = { render: Default, play: async ({ canvasElement }: Context) => {
  await userEvent.click(canvasElement.querySelector('[role="columnheader"]')!)
} }
export const Filtered = { render: Default, play: async ({ canvasElement }: Context) => {
  await userEvent.type(canvasElement.querySelector('input')!, 'SG-179')
} }
export const Selected = { render: Default, play: async ({ canvasElement }: Context) => {
  await userEvent.click(canvasElement.querySelector('[role="rowheader"]')!)
} }
export const Hover = { render: Default, play: interaction('.data-table input', 'hover') }
export const Focus = { render: Default, play: interaction('.data-table input', 'focus') }

const runs = Array.from({ length: 10000 }, (_, index) => ({
  id: 'Run ' + (index + 1), alarms: index % 5,
  title: queue[index % queue.length].title, owner: queue[index % queue.length].assignee,
}))
type Run = typeof runs[number]
const runColumns = [
  { id: 'id', label: 'Run', width: 120, value: (row: Run) => row.id },
  { id: 'alarms', label: 'Alarms', width: 110, value: (row: Run) => row.alarms },
  { id: 'title', label: 'Task', width: 460, value: (row: Run) => row.title },
  { id: 'owner', label: 'Owner', width: 240, value: (row: Run) => row.owner },
]

export function TenThousandRuns() {
  const [records, setRecords] = React.useState(runs)
  const [density, setDensity] = React.useState<'compact' | 'standard' | 'relaxed'>('standard')
  return <div className="designed">
    <label>Density <select value={density} onChange={e => setDensity(e.target.value as typeof density)}>
      <option>compact</option><option>standard</option><option>relaxed</option>
    </select></label>
    <button onClick={() => setRecords(rows => rows.map(row =>
      row.id === 'Run 42' ? { ...row, alarms: row.alarms + 1 } : row,
    ))}>Update run 42</button>
    <DataTable label="runs" records={records} columns={runColumns} density={density} snapshot={TimesSample.snapshot} />
  </div>
}
