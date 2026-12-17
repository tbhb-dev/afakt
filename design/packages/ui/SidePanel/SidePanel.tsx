import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import '../Designed/Designed.css'
export function SidePanel(props: { children: React.ReactNode } | React.ComponentProps<typeof ReleasePanel>) {
  if ('children' in props) return <aside className="cell">{props.children}</aside>
  return <ReleasePanel {...props} />
}

type Issue = { title: string; id: string; phase: string; readiness: string }
function ReleasePanel({ unavailable = false, pending = false, readOnly = false, records }: {
  unavailable?: boolean
  pending?: boolean
  readOnly?: boolean
  records: Issue[]
}) {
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
