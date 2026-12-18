import React from 'react'
import './Kbd.css'

export function Kbd({ children }: { children: string }) {
  return <kbd className="afakt-kbd">{children}</kbd>
}
