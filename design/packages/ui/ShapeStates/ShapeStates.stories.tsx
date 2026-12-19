import React from 'react'
import { Checkbox } from '../Checkbox/Checkbox'
import { RadioGroup } from '../RadioGroup/RadioGroup'
import { Select } from '../Select/Select'
import { Slider } from '../Slider/Slider'
import { Switch } from '../Switch/Switch'
import { Toggle } from '../Toggle/Toggle'
import { Button } from '../Button/Button'
import { AlarmBadge } from '../AlarmBadge/AlarmBadge'
import { Screen } from '@afakt/fixtures'
import '../Disabled/Disabled.css'

export default { tags: ['draft'], title: 'Foundation/Shapes', parameters: { layout: 'fullscreen' } }

function Report({ selected = false, focus = false, disabled = false }) {
  const [chosen, choose] = React.useState(selected)
  return (
    <Screen title="Build reports">
      <section className="cell">
        <h2>Polar route replay</h2>
        <div className="row">
          <Button autoFocus={focus} disabled={disabled} aria-pressed={chosen} onClick={() => choose(!chosen)}>
            {chosen ? '✓ Selected' : 'Select report'}
          </Button>
          <Button primary disabled={disabled} onClick={() => choose(true)}>Use this report</Button>
        </div>
        <label>Report name
          <span className="reticle"><input className="rx-input" disabled={disabled} defaultValue="Receiver handover" /></span>
        </label>
        <label>Notes <span className="signal">Optional</span>
          <span className="reticle"><textarea disabled={disabled} /></span>
        </label>
        <Checkbox disabled={disabled} defaultChecked>Include deployment proof</Checkbox>
        <RadioGroup
          aria-label="Revision"
          options={['Current revision', 'Last passing revision']}
          defaultValue="Current revision"
          disabled={disabled}
        />
      </section>
    </Screen>
  )
}

export const Rest = () => <Report />
export const Selected = () => <Report selected />
export const Focus = () => <Report focus />
export const SelectedAndFocused = () => <Report selected focus />
export const Disabled = () => <Report disabled selected />
export const Urgent = () => (
  <Screen title="Receiver coverage" counts={{ 'Active alarms': 1 }}>
    <section className="cell" style={{ borderInlineStartWidth: 'var(--afakt-stroke-urgent-width)' }}>
      <AlarmBadge priority={1} count="INC-42" cause="Route updates stopped · Switch to standby" />
    </section>
  </Screen>
)

export const SharedEdges = () => (
  <Screen title="Replay stages">
    <table className="spec">
      <thead><tr><th>Stage</th><th>Result</th></tr></thead>
      <tbody>
        <tr><th scope="row">◇ Capture</th><td>Complete</td></tr>
        <tr><th scope="row">◇ Verify</th><td>Running</td></tr>
      </tbody>
    </table>
  </Screen>
)

export const DisabledControls = () => (
  <Screen title="Replay settings">
    <section className="cell">
      <p>Replay in progress · Settings unlock after verification</p>
      <div className="row">
        Host
        <Select disabled defaultValue="North" options={['North', 'South']} />
        <Toggle disabled defaultPressed>Keep trace</Toggle>
      </div>
      <Switch disabled defaultChecked>Verify checkpoint signatures</Switch>
      <span>Parallel checks</span>
      <Slider disabled max={8} defaultValue={[4]} />
    </section>
  </Screen>
)
