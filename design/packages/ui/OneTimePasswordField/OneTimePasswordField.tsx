import React from 'react'
import { unstable_OneTimePasswordField as R } from 'radix-ui'
import './OneTimePasswordField.css'
import '../Controls/Controls.css'

export function OneTimePasswordField({
  invalid,
  ...props
}: Omit<React.ComponentProps<typeof R.Root>, 'children'> & {
  /** Marks each of the six digits as invalid. */
  invalid?: boolean
}) {
  return (
    <R.Root className="rx-row rx-otp" validationType="numeric" {...props}>
      {Array.from({ length: 6 }, (_, i) => (
        <span className="reticle" key={i}>
          <R.Input
            aria-label={`Digit ${i + 1}`}
            className="rx-input"
            aria-invalid={invalid}
          />
        </span>
      ))}
    </R.Root>
  )
}
