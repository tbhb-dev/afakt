import React from 'react'
import { Pair } from './pair'
import { SbC30ContentExamplesFailure as failure, SbC30ContentExamplesRecovery as recovery } from '@afakt/fixtures'

function CommandBlock({ children }: { children: string }) {
  return <pre><code>{children}</code></pre>
}

export const FailureAndRecovery = () => (
  <Pair rule="Include recovery on the same stderr line"
    good={<CommandBlock>{failure + ' ' + recovery}</CommandBlock>}
    bad={<CommandBlock>{failure}</CommandBlock>} />
)

export default {
  tags: ['draft'],
  title: 'Content/Command-line messages',
  parameters: { layout: 'fullscreen' },
}
