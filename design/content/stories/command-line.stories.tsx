import React from 'react'
import { Pair } from './pair'
import { failure, recovery } from '../../_lib/fixtures/sb-c30-content-examples'

function CommandBlock({ children }: { children: string }) {
  return <pre><code>{children}</code></pre>
}

export const FailureAndRecovery = () => (
  <Pair rule="Include recovery on the same stderr line"
    good={<CommandBlock>{failure + ' ' + recovery}</CommandBlock>}
    bad={<CommandBlock>{failure}</CommandBlock>} />
)

export default {
  title: 'Content/Command-line messages',
  parameters: { layout: 'fullscreen' },
}
