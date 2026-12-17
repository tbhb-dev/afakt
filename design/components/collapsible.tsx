import { RecordText } from '../_lib/record-text'
import React from 'react'
import { Collapsible as R } from 'radix-ui'
import './collapsible.css'
import '../_lib/controls.css'

export function Collapsible({
  label,
  ...props
}: React.ComponentProps<typeof R.Root> & { label: string }) {
  return (
    <R.Root className="rx-collapse" {...props}>
      <span className="reticle"><R.Trigger className="rx-control"><RecordText>{label}</RecordText></R.Trigger></span>
      <R.Content><RecordText>{props.children}</RecordText></R.Content>
    </R.Root>
  )
}
