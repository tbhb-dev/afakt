// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { phases } from "../records/language/lifecycle"
import "./PhaseDetails.css"

type Execution = (typeof phases)[string]["execution"]

export default function PhaseDetails({ phase, example }: { phase: string; example?: Partial<Execution> }) {
  const record = phases[phase]
  const { input, output, state, effect, failure } = { ...record.execution, ...example }
  return <div className="phase-details">
    <details open>
      <summary>Execution</summary>
      <dl>
        <dt>Input</dt><dd>{input}</dd>
        <dt>Output</dt><dd>{output}</dd>
        <dt>State change</dt><dd>{state ?? "None"}</dd>
        <dt>Side effects</dt><dd>{effect ?? "None in this model"}</dd>
        <dt>Failure modes</dt><dd>{failure}</dd>
      </dl>
    </details>
    <details>
      <summary>Contract</summary>
      <dl>
        <dt>Constraint</dt><dd>{record.constraint ?? "No external constraint identified."}</dd>
        <dt>Requirement</dt><dd>{record.requirement}</dd>
        <dt>Precondition</dt><dd>{record.precondition}</dd>
        <dt>Postcondition</dt><dd>{record.postcondition}</dd>
        <dt>Invariants</dt><dd>{record.invariants.map(id =>
          <a key={id} href={"/knowledge/engineering/architecture/workflow-engine/invariants/#" +
            (id === "INV-010" ? "check-the-boundary-with-services" :
              ["INV-002", "INV-004"].includes(id) ? "check-the-definition" : "check-execution-and-recovery")}>{id}</a>)}</dd>
      </dl>
    </details>
    <details>
      <summary>Durability</summary>
      <p>{record.durability}</p>
    </details>
    <details>
      <summary>Simulation and verification</summary>
      <dl>
        <dt>Simulation</dt><dd>{record.simulation}</dd>
        <dt>Static analysis</dt><dd>{record.staticCheck}</dd>
        <dt>Model check</dt><dd>{record.modelCheck}</dd>
        <dt>Runtime check</dt><dd>{record.runtimeCheck}</dd>
      </dl>
    </details>
  </div>
}
