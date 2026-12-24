import React from 'react'
import {
  Cell, Column, Row, Table, TableBody, TableHeader, TableLayout, Virtualizer,
  type SortDescriptor,
} from 'react-aria-components'
import { RecordText } from '../RecordText/RecordText'
import { Time } from '../Time/Time'
import '../Designed/Designed.css'
import './DataTable.css'

type Entry = { id: string }
export type Field<T> = {
  id: string
  label: string
  width: number
  value: (row: T) => string | number
  render?: (row: T) => React.ReactNode
}

class PinnedLayout extends TableLayout<Entry> {
  protected override isStickyColumn(node: { index: number }) {
    return node.index < 2
  }
}

function inDataRow(target: EventTarget | null) {
  return target instanceof Element && target.closest('[role="row"][data-key]')
}

const compare = new Intl.Collator('en', { numeric: true }).compare

export function DataTable<T extends Entry>({
  records, columns, label, snapshot, stale = false, density = 'standard',
}: {
  /** The rows. Each one needs a unique `id`. */
  records: T[]
  /** The columns, in order. The first one names the row and sorts the table at the start. `width` is in pixels, `value` returns what to sort and filter by, and `render` returns the cell when it isn't that value. */
  columns: Field<T>[]
  /** What the rows are, in lower case and plural, such as `runs`. It names the table and its filter. */
  label: string
  /** When the rows were read, in ISO 8601 format. */
  snapshot: string
  /** Shows `snapshot` as the last good time of stale rows. */
  stale?: boolean
  /** The height of the rows. */
  density?: 'compact' | 'standard' | 'relaxed'
}) {
  const [sort, setSort] = React.useState<SortDescriptor>({
    column: columns[0].id, direction: 'ascending',
  })
  const [filter, setFilter] = React.useState('')
  const [selected, setSelected] = React.useState('')
  const caption = React.useId()
  // Keep live values current but defer reordering until navigation leaves the rows.
  const [order, setOrder] = React.useState<Map<string, number> | null>(null)
  const rows = React.useMemo(() => {
    const query = filter.trim().toLowerCase()
    const { value } = columns.find(column => column.id === sort.column)!
    const matches = records.filter(row => !query || columns.some(column =>
      String(column.value(row)).toLowerCase().includes(query),
    ))
    if (order) {
      return matches.sort((a, b) =>
        (order.get(a.id) ?? order.size) - (order.get(b.id) ?? order.size))
    }
    return matches.sort((a, b) => compare(String(value(a)), String(value(b))) *
      (sort.direction === 'ascending' ? 1 : -1))
  }, [records, columns, filter, sort, order])
  const current = rows.find(row => row.id === selected)
  const measure = React.useRef<HTMLSpanElement>(null)
  const [height, setHeight] = React.useState(0)
  React.useLayoutEffect(() => {
    const element = measure.current!
    const readHeight = () => setHeight(element.offsetHeight)
    readHeight()
    const observer = new ResizeObserver(readHeight)
    observer.observe(element)
    return () => observer.disconnect()
  }, [])

  return (
    <section className="data-table" data-density={density}
      onFocusCapture={event => {
        if (!order && inDataRow(event.target)) {
          setOrder(new Map(rows.map((row, index) => [row.id, index])))
        }
      }}
      onBlurCapture={event => {
        if (!inDataRow(event.relatedTarget)) setOrder(null)
      }}>
      <span ref={measure} className="row-measure" aria-hidden />
      <label>
        Filter {label}{' '}
        <span className="reticle">
          <input value={filter} onChange={event => setFilter(event.target.value)} />
        </span>
      </label>
      <p id={caption}>{label} · {stale ? 'Stale · Last good ' : ''}<Time iso={snapshot} /></p>
      <p role="status">
        {rows.length ? <RecordText>{rows.length + ' ' + label}</RecordText> : 'No matching ' + label}
        {current && <RecordText>{' · Selected ' + current.id}</RecordText>}
      </p>
      {height > 0 && <Virtualizer layout={PinnedLayout} layoutOptions={{ rowHeight: height, headingHeight: height }}>
        <Table aria-label={label} aria-describedby={caption} selectionMode="single"
          selectedKeys={current ? [current.id] : []}
          onSelectionChange={keys => setSelected(keys === 'all' ? '' : String([...keys][0] ?? ''))}
          sortDescriptor={sort} onSortChange={setSort}>
          <TableHeader columns={columns}>
            {column => (
              <Column id={column.id} isRowHeader={column === columns[0]}
                width={column.width} allowsSorting>
                {({ sortDirection }) => <>{column.label}
                  <span aria-hidden>{sortDirection === 'ascending' ? ' ↑' : sortDirection ? ' ↓' : ''}</span>
                </>}
              </Column>
            )}
          </TableHeader>
          <TableBody items={rows} dependencies={[columns]}>
            {row => (
              <Row id={row.id} textValue={row.id} columns={columns}>
                {column => <Cell>{column.render ? column.render(row) :
                  <RecordText>{column.value(row)}</RecordText>}</Cell>}
              </Row>
            )}
          </TableBody>
        </Table>
      </Virtualizer>}
    </section>
  )
}
