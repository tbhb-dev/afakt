import React from 'react'
import { Accordion as R } from 'radix-ui'
import './Accordion.css'
import '../Controls/Controls.css'

export function Accordion(props: React.ComponentProps<typeof R.Root>) {
  return <R.Root className="rx-accordion" {...props} />
}
