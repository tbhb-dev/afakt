import React from 'react'
import { Time } from '../_lib/time'
import { sample } from '../_lib/fixtures/times'
import { Chart, Values } from './charts'
import { Metro } from '../components/metro'
export default { title: 'Data visualization/Flow charts' }
export const Default = () => (
  <Chart
    title="Cycle 18 · Closure blocked"
    finding="Both issues must pass. SG-179 is missing a release feed result."
  >
    <Diagram area="Cycle"/>
    <Values
      caption="Required checks"
      headers={[
        'Prerequisite',
        'Dependent',
        'Gate',
        'State',
        'Owner',
        'Due',
      ]}
      rows={[
        ['SG-176', 'Cycle 18', 'Board', 'Passed', 'Ada Chen', <Time iso={sample.reported} />],
        [
          <a href="#feed">SG-179</a>,
          'Cycle 18',
          'Feed',
          'Missing',
          'Sam Park',
          <Time iso={sample.due} />,
        ],
      ]}
    />
    <p id="feed">SG-179 · Release feed timed out at <Time iso={sample.retry} /></p>
    <Metro workflow="issue" />
  </Chart>
)

import { Surface } from './evidence'
import { Dependencies, Diagram } from './dependencies'
export const PipelineReturn = () => (
  <Surface>
    <Dependencies area="Factory" />
  </Surface>
)
export const CanaryBranch = () => (
  <Surface>
    <Dependencies area="Release" />
  </Surface>
)
export const MilestoneJoin = () => (
  <Surface page="Plan board">
    <Dependencies area="Planning" />
  </Surface>
)
export const SharedHost = () => (
  <Surface page="Health and capacity">
    <Dependencies area="Platform" />
  </Surface>
)
export const CitationAndDecision = () => (
  <Surface page="Knowledge overview">
    <Dependencies area="Knowledge" />
  </Surface>
)
export const BuildRoute = () => (
  <Surface>
    <Metro workflow="build" />
  </Surface>
)
