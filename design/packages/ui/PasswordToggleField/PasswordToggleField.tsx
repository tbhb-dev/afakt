import React from 'react'
import { unstable_PasswordToggleField as R } from 'radix-ui'
import './PasswordToggleField.css'
import '../Controls/Controls.css'

export function PasswordToggleField({
  invalid,
  disabled,
  defaultVisible,
  ...props
}: React.ComponentProps<typeof R.Input> & {
  /** Marks the field as invalid. */
  invalid?: boolean
  /** Starts with the password shown. */
  defaultVisible?: boolean
}) {
  return (
    <R.Root defaultVisible={defaultVisible}>
      <div className="rx-row rx-password">
        <span className="reticle">
          <R.Input
            className="rx-input"
            aria-invalid={invalid}
            disabled={disabled}
            {...props}
          />
        </span>
        <span className="reticle">
          <R.Toggle className="rx-control" disabled={disabled}>
            <R.Slot visible="Hide" hidden="Show" />
          </R.Toggle>
        </span>
      </div>
    </R.Root>
  )
}
