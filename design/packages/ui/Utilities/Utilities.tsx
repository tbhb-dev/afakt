import React from 'react'
import {
  AccessibleIcon as Icon,
  Direction,
  Portal as Layer,
  Slot as Child,
  VisuallyHidden as Hidden,
} from 'radix-ui'
import './Utilities.css'
import '../Controls/Controls.css'

export function AccessibleIcon(props: React.ComponentProps<typeof Icon.Root> & {
  /** The name a screen reader announces in place of the icon. */
  label: string
  /** The icon, as exactly one element. */
  children: React.ReactElement
}) {
  return <Icon.Root {...props} />
}
export const DirectionProvider: typeof Direction.Provider = Direction.Provider
export function Portal(props: React.ComponentProps<typeof Layer.Root>) {
  return <Layer.Root className="rx-panel rx-portal" {...props} />
}
export function Slot(props: React.ComponentProps<typeof Child.Root>) {
  return <span className="reticle"><Child.Root className="rx-control" {...props} /></span>
}
export const VisuallyHidden = Hidden.Root
