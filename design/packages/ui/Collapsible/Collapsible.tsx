import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { Collapsible as R } from 'radix-ui'
import './Collapsible.css'
import '../Controls/Controls.css'

export function Collapsible({
  label,
  ...props
}: React.ComponentProps<typeof R.Root> & {
  /** The text of the button that opens and closes the content. */
  label: string
  /** The content that opens and closes. */
  children?: React.ReactNode
}) {
  return (
    <R.Root className="rx-collapse" {...props}>
      <span className="reticle"><R.Trigger className="rx-control"><RecordText>{label}</RecordText></R.Trigger></span>
      <R.Content><RecordText>{props.children}</RecordText></R.Content>
    </R.Root>
  )
}
