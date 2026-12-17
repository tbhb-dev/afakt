import { RecordText } from '../_lib/record-text'
import React from 'react'
import { Button } from '../components/button'
import { Screen, Sheet, Work } from './interaction-patterns'
import { Activity } from './agent-activity'
export default {
  title: 'Patterns/Agent activity',
  parameters: { layout: 'fullscreen' },
}
export const RunTimeline = () => <Timeline />
function Timeline({
  linked = false,
  ...props
}: React.ComponentProps<typeof Activity> & { linked?: boolean }) {
  const [shown, show] = React.useState(linked)
  const trigger = React.useRef<HTMLButtonElement>(null)
  return (
    <Screen title="Trace reconnect">
      <p><RecordText>Run FL-82 · Replay audit / flightlab/flight</RecordText></p>
      <Activity {...props} />
      <Button ref={trigger} onClick={() => show(true)}>
        Inspect linked issue
      </Button>
      {shown && (
        <Sheet
          title="Checkpoint replay"
          close={() => {
            show(false)
            requestAnimationFrame(() => trigger.current?.focus())
          }}
        >
          <Work panel />
        </Sheet>
      )}
    </Screen>
  )
}

export const ClosedWithFailure = () => <Timeline collapsed />
export const RecordedInput = () => <Timeline expanded={0} />
export const FailedTool = () => <Timeline expanded={1} />
export const MissingEvidence = () => <Timeline expanded={2} />
export const RetryRecovered = () => <Timeline expanded={1} recovered />
export const UnknownPlanLength = () => <Timeline known={false} />
export const StepFocus = () => <Timeline expanded={1} focus />

export const LinkedIssueSheet = () => <Timeline expanded={1} linked />
