// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { useState } from "react"
import PhaseDetails from "./PhaseDetails"
import { phases, paths } from "../records/language/lifecycle"
import "./GuardStepper.css"
import "./StepLifecycle.css"

const scenarios = { success: "Success", skip: "Skip", absent: "Skip without output", retry: "Retry", limit: "At limit" }
type Scenario = keyof typeof scenarios
export default function StepLifecycle() {
  const [scenario, select] = useState<Scenario>("success")
  const [index, seek] = useState(0)
  const path = paths[scenario]
  const { visits, attempts, phase } = path[index]
  const base = phases[phase].example
  const example = { ...base, ...base.cases?.[scenario + "." + attempts] }

  return <section className="guard-stepper lifecycle not-content" aria-label="Call lifecycle">
    <div className="guard-controls" role="group" aria-label="Scenario">
      {(Object.keys(scenarios) as Scenario[]).map(key =>
        <button key={key} aria-pressed={key === scenario}
          onClick={() => { select(key); seek(0) }}>{scenarios[key]}</button>)}
    </div>
    <div className="lifecycle-track">
      {path.map((row, i) => {
        const attempt = phases[row.phase].group === "attempt"
        return <button key={i} aria-current={i === index ? "step" : undefined}
          data-phase={i === index ? "current" : i < index ? "past" : "future"}
          onClick={() => seek(i)}>
          <span>{i + 1}</span>{phases[row.phase].example.label}
          {attempt && <small>Attempt {row.attempts}</small>}
        </button>
      })}
    </div>
    <div className="guard-controls">
      <button disabled={!index} onClick={() => seek(index - 1)}>← Back</button>
      <button onClick={() => seek(0)}>Restart</button>
      <button disabled={index === path.length - 1} onClick={() => seek(index + 1)}>Next →</button>
    </div>
    <div className="guard-rule" aria-live="polite" aria-atomic="true">
      <strong>{example.label}</strong> · Visits added {visits} · Attempts {attempts}
      <div>{example.description}</div>
      <PhaseDetails phase={phase} example={example} />
    </div>
  </section>
}
