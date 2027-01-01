// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { useState } from "react"
import "./GuardStepper.css"

// Fixed snapshots for the two rules under discussion. Counts belong to publish.
const approvedReview = {
  label: "Review", visits: 0, attempts: 0,
  facts: ["Review complete", "Approved"], result: "The review result is available.",
}
const declinedReview = { ...approvedReview, facts: ["Review complete", "Declined"] }
const enter = {
  label: "Enter publish", visits: 1, attempts: 0,
  facts: ["Route to publish", "No route guard"], result: "Open a visit to publish.",
}
const bypass = {
  label: "Bypass publish", visits: 0, attempts: 0,
  facts: ["Approval required", "Declined"], result: "Go straight to archive.",
}
const skip = {
  label: "Skip call", visits: 1, attempts: 0,
  facts: ["Approval required", "Declined"], result: "Record a skip and go to archive.",
}
const call = {
  label: "Start call", visits: 1, attempts: 1,
  facts: ["Visit open", "No step guard"], result: "Start the first attempt.",
}
const notify = {
  label: "Notify", visits: 1, attempts: 1,
  facts: ["Call succeeded", "Next is notify"], result: "Close the visit and go to notify.",
}
const approval = ["Approval required", "Approved"]
const approvedPaths = [
  [approvedReview, { ...enter, facts: approval }, call, notify],
  [approvedReview, enter, { ...call, facts: approval }, notify],
]
const declinedPaths = [[declinedReview, bypass], [declinedReview, enter, skip]]

const placements = ["Route guard", "Step guard"]

export default function GuardStepper() {
  const [approved, setApproved] = useState(false)
  const [position, setPosition] = useState(1)
  const [lane, setLane] = useState(1)
  const paths = approved ? approvedPaths : declinedPaths
  const last = paths[1].length - 1
  const selected = paths[lane][position]

  function move(index: number) {
    setPosition(index)
    if (!paths[lane][index]) setLane(1)
  }

  return (
    <section className="guard-stepper not-content" aria-label="Compare guard placement">
      <div className="guard-controls" role="group" aria-label="Review result">
        <strong>Review result</strong>
        {[false, true].map(value => (
          <button key={String(value)} type="button" aria-pressed={value === approved}
            onClick={() => { setApproved(value); setPosition(1) }}>
            {value ? "Approved" : "Declined"}
          </button>
        ))}
      </div>
      <div className="guard-paths">
        {paths.map((path, i) => {
          const current = path[Math.min(position, path.length - 1)]
          return (
            <div key={placements[i]} role="group" aria-label={placements[i]}>
              <strong>{placements[i]}</strong>
              {path.map(({ label }, j) => (
                <button key={label} type="button"
                  aria-pressed={lane === i && position === j}
                  data-phase={j === Math.min(position, path.length - 1) ? "current" : j < position ? "past" : "future"}
                  onClick={() => { setLane(i); setPosition(j) }}>
                  {label}
                </button>
              ))}
              <span>{current.visits} {current.visits === 1 ? "visit" : "visits"} · {current.attempts} {current.attempts === 1 ? "attempt" : "attempts"}</span>
            </div>
          )
        })}
      </div>
      <div className="guard-controls">
        <button type="button" disabled={!position} onClick={() => move(position - 1)}>← Back</button>
        <span>Frame {position + 1} of {last + 1}</span>
        <button type="button" onClick={() => move(position === last ? 0 : position + 1)}>
          {position === last ? "Restart" : "Next →"}
        </button>
      </div>
      <div className="guard-rule" aria-live="polite" aria-atomic="true">
        <strong>{placements[lane]} · {selected.label}</strong>
        <div className="guard-facts">
          {selected.facts.map(fact => <span key={fact}>{fact}</span>)}
        </div>
        <div>{selected.result}</div>
      </div>
    </section>
  )
}
