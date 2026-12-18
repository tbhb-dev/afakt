import React from 'react'
import { Faceplate } from './Faceplate'

export default { title: 'Components/Faceplate', component: Faceplate }

export const Default = () => (
  <Faceplate kind="Run" id="42" state="Running"
    overview={<><p>Testing the release</p><a href="/runs/42">Open run 42</a></>}
    evidence="Build passed" trends="Duration down 2 min"
    configuration="Linux runner" alarms="No active alarms" />
)

export const PullRequest = () => (
  <Faceplate kind="PR" id="#18" state="Waiting" priority="P2"
    overview="Waiting for checks" evidence="Build log unavailable" trends="Wait up 5 min"
    configuration="Two reviews required" alarms="P2 · Runner offline" />
)
