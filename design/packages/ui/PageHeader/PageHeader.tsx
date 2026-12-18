import React from 'react'

export function PageHeader({ title, children }: { title: string; children?: React.ReactNode }) {
  return <header className="rx-stack"><h1>{title}</h1>{children}</header>
}
