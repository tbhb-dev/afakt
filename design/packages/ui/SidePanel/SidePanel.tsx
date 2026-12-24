import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import '../Designed/Designed.css'
type Issue = { title: string; id: string; phase: string; readiness: string }
type ReleaseProps = {
  records: Issue[]
  unavailable?: boolean
  pending?: boolean
  readOnly?: boolean
}

export function SidePanel({ unavailable = false, pending = false, readOnly = false, ...props }: {
  /** Fixed content for the panel. Pass either this or `records`. The other props have no effect with it. */
  children?: React.ReactNode
  /** The records that a reader can open beside a reply. The panel offers the first two. */
  records?: Issue[]
  /** Shows that the open record's detail can't load. */
  unavailable?: boolean
  /** Shows that the open record's detail is loading. */
  pending?: boolean
  /** Makes the reply read-only. */
  readOnly?: boolean
} & ({ children: React.ReactNode } | ReleaseProps)) {
  if ('children' in props) return <aside className="cell">{props.children}</aside>
  return <ReleasePanel {...{ unavailable, pending, readOnly }} records={props.records} />
}

function ReleasePanel({ unavailable, pending, readOnly, records }: ReleaseProps) {
  const [item, set] = React.useState<Issue>()
  const [loading, load] = React.useState(false)
  const heading = React.useRef<HTMLHeadingElement>(null)
  const trigger = React.useRef<HTMLButtonElement>(null)
  const id = React.useId()
  React.useEffect(() => {
    if (item) {
      load(true)
      const timer = setTimeout(() => load(false), 350)
      return () => clearTimeout(timer)
    }
  }, [item])
  return (
    <div className="pair">
      <div>
        <h3>Release thread</h3>
        <span className="reticle">
          <textarea
            aria-label="Draft reply"
            readOnly={readOnly}
            defaultValue="Can we retry the feed?"
          />
        </span>
        {records.slice(0, 2).map((i) => (
          <div key={i.id}>
            <span className="reticle">
              <button aria-pressed={item === i} onClick={() => set(i)}>
                <RecordText>Preview {i.id}</RecordText>
              </button>
            </span>
          </div>
        ))}
        <span className="reticle">
          <button
            ref={trigger}
            aria-disabled={!item}
            onClick={() => item && heading.current?.focus()}
          >
            Open record
          </button>
        </span>
      </div>
      <aside aria-labelledby={id}>
        <h3 id={id} ref={heading} tabIndex={-1}>
          {item?.title || 'Select an issue'}
        </h3>
        <div role="status">
          {item &&
            (pending || loading ? (
              'Loading…'
            ) : unavailable ? (
              'Unavailable · Record archived'
            ) : (
              <>
                <p>
                  <RecordText>{item.id} · {item.phase} · {item.readiness}</RecordText>
                </p>
                <a href={'#' + id + '-proof'}><RecordText>Read {item.id} evidence</RecordText></a>
                <p id={id + '-proof'}>
                  {item.id === 'SG-179'
                    ? 'Feed timed out. Retry the release check.'
                    : 'Review pending. Confirm acceptance criteria.'}
                </p>
              </>
            ))}
        </div>
        {item && (
          <span className="reticle">
            <button
              onClick={() => {
                trigger.current?.focus()
                set(undefined)
              }}
            >
              Back
            </button>
          </span>
        )}
      </aside>
    </div>
  )
}
