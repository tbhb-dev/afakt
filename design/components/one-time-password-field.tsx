import React from 'react'
import { unstable_OneTimePasswordField as R } from 'radix-ui'
import './one-time-password-field.css'
import '../_lib/controls.css'

export function OneTimePasswordField({
  invalid,
  ...props
}: React.ComponentProps<typeof R.Root> & { invalid?: boolean }) {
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
