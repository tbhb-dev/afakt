import React from 'react'
import { Accordion as R } from 'radix-ui'
import './Accordion.css'
import '../Controls/Controls.css'

export function Accordion(props: React.ComponentProps<typeof R.Root> & {
  /** Whether one item or several can be open at a time. */
  type: 'single' | 'multiple'
  /** The items, built from `Accordion` in `radix-ui`. */
  children?: React.ReactNode
}) {
  return <R.Root className="rx-accordion" {...props} />
}
