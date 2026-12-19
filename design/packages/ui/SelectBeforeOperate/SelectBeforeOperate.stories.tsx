import React from 'react'
import { SelectBeforeOperate } from './SelectBeforeOperate'

export default { tags: ['experimental'], title: 'Components/Select before operate', component: SelectBeforeOperate }

export function StopRun() {
  const [stopped, stop] = React.useState(false)
  return (
    <section className="spec">
      <h2>Route replay · <code>RUN-48</code></h2>
      <p>Stopping discards the unfinished replay.</p>
      {stopped ? <button autoFocus type="button" onClick={() => stop(false)}>Reset example</button>
        : <SelectBeforeOperate action="stop replay" onConfirm={() => stop(true)} />}
      <p role="status">{stopped ? 'Replay stopped.' : 'Replay running.'}</p>
    </section>
  )
}
