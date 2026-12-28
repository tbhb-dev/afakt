import { Outlet } from 'react-router'

export function Frame() {
  return (
    <>
      <header>afakt</header>
      <nav aria-label="Main" />
      <main>
        <Outlet />
      </main>
    </>
  )
}
