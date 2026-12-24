import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { Toolbar as R } from 'radix-ui'
import './Toolbar.css'
import '../Controls/Controls.css'

export function Toolbar({
  label,
  disabled,
  pressed,
  ...props
}: Omit<React.ComponentProps<typeof R.Root>, 'children'> & {
  /** Names the toolbar, and follows Open on its first button. */
  label: string
  /** Turns off both buttons. */
  disabled?: boolean
  /** Starts with Watch on. Later changes have no effect. */
  pressed?: boolean
}) {
  return (
    <R.Root className="rx-toolbar" aria-label={label} {...props}>
      <span className="reticle">
        <R.Button className="rx-item" disabled={disabled}>
          <RecordText>Open {label}</RecordText>
        </R.Button>
      </span>
      <R.Separator />
      <R.ToggleGroup type="multiple" defaultValue={pressed ? ['watch'] : []}>
        <span className="reticle">
          <R.ToggleItem className="rx-control" disabled={disabled} value="watch">
            Watch
          </R.ToggleItem>
        </span>
      </R.ToggleGroup>
    </R.Root>
  )
}
