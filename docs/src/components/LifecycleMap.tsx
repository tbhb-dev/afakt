// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { useState } from "react"
import PhaseDetails from "./PhaseDetails"
import { phases, groups, next } from "../records/language/lifecycle"
import "./GuardStepper.css"
import "./LifecycleMap.css"

export default function LifecycleMap() {
  const [selected, select] = useState("guard")
  const targets = next[selected]
  const node = (phase: string) => (
    <button key={phase} className={phases[phase].kind === "hook" ? "map-hook" : undefined}
      aria-description={phases[phase].kind === "hook" ? "Lifecycle hook" : undefined}
      data-next={targets.has(phase)} aria-pressed={selected === phase} onClick={() => select(phase)}>
      {phases[phase].label}
    </button>
  )
  const sequence = (group: string, arrow: string) => groups[group].flatMap((id, i) =>
    i ? [<span key={id + "-arrow"}>{arrow}</span>, node(id)] : [node(id)])
  return <section className="guard-stepper lifecycle-map not-content" aria-label="Step lifecycle model">
    <div className="map-key">
      <span className="map-hook">Hook</span>
      <span>Interpreter action</span>
    </div>
    <div className="map-entry">
      {sequence("entry", "At limit →")}
    </div>
    <div className="map-flow">↓ Entry allowed</div>
    <div className="map-visit">
      <strong>Visit</strong>
      <div className="map-pair">{sequence("input", "→")}</div>
      <div className="map-flow">↓</div>
      {groups.guard.map(node)}
      <div className="map-branches">
        <div>
          <div className="map-flow">↓ True</div>
          <div className="map-attempt">
            <strong>Per attempt</strong>
            {sequence("attempt", "↓")}
          </div>
          <div className="map-retry">
            <strong>On retry</strong>
            {sequence("retry", "↓")}
            <span>↻ Before execution</span>
          </div>
          <div className="map-flow">↓ On success</div>
        </div>
        <div className="map-skip">
          <div className="map-flow">↓ False</div>
          {groups.skip.map(node)}
          <span>Zero attempts</span>
          <span>Without a binding, go to Before completion.</span>
        </div>
      </div>
      <strong>With an output binding</strong>
      <div className="map-sequence">
        {groups.output.map(node)}
      </div>
      <div className="map-flow">↓ With or without output</div>
      <div className="map-sequence">
        {groups.completion.map(node)}
      </div>
    </div>
    <div className="map-flow">↓</div>
    {groups.route.map(node)}
    <div className="map-inspector" aria-live="polite" aria-atomic="true">
      <strong>{phases[selected].label}</strong>
      <div>{phases[selected].description}</div>
      <PhaseDetails phase={selected} />
      <small>{targets.size ? "Next → " + [...targets].map(id => phases[id].label).join(" or ") : "End of this path"}</small>
    </div>
  </section>
}
