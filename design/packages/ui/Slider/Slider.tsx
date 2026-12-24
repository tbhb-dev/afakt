import React from 'react'
import { Slider as R } from 'radix-ui'
import './Slider.css'
import '../Controls/Controls.css'

export function Slider({
  invalid,
  ...props
}: Omit<React.ComponentProps<typeof R.Root>, 'children'> & {
  /** Marks each thumb as invalid. */
  invalid?: boolean
}) {
  return (
    <R.Root className="rx-slider" {...props}>
      <R.Track>
        <R.Range />
      </R.Track>
      {(props.value ?? props.defaultValue ?? [0]).map((_, index, values) => (
        <R.Thumb
          key={index}
          aria-label={
            values.length === 1
              ? 'Parallel checks'
              : index === 0
                ? 'Minimum checks'
                : 'Maximum checks'
          }
          aria-invalid={invalid}
        />
      ))}
    </R.Root>
  )
}
