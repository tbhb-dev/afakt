import React from 'react'
import './Kbd.css'

export function Kbd({ children }: {
  /** The name of the key or keys, as one string. */
  children: string
}) {
  return <kbd className="afakt-kbd">{children}</kbd>
}
