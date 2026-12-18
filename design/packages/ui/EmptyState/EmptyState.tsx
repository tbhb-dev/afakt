import React from 'react'

export function EmptyState({ title, children }: { title: string; children: React.ReactNode }) {
  return <section className="rx-stack"><h2>{title}</h2>{children}</section>
}
