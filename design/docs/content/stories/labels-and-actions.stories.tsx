import React from 'react'
import { Pair } from './pair'
import { DropdownMenu as Menu } from 'radix-ui'
import { DropdownMenu } from '@afakt/ui'
import { Button } from '@afakt/ui'
import { SbC30ContentExamplesSessionWarning as sessionWarning } from '@afakt/fixtures'

export const Buttons = () => (
  <Pair rule="Name the effect" good={<Button>Clear filter</Button>} bad={<Button>OK</Button>} />
)

export const Menus = () => (
  <Pair rule="Open each menu to compare macOS command capitalization"
    good={<DropdownMenu label="Issue #42"><Menu.Item className="rx-item">Open in New Window</Menu.Item></DropdownMenu>}
    bad={<DropdownMenu label="Issue #42"><Menu.Item className="rx-item">Open in new window</Menu.Item></DropdownMenu>} />
)

export const Confirmations = () => (
  <Pair rule="Explain the consequence and make keeping access the default"
    good={<><strong>Revoke operator session 7?</strong>{sessionWarning}
      <div className="rx-row"><Button primary>Keep session</Button><Button>Revoke session</Button></div></>}
    bad={<><strong>Revoke operator session 7?</strong><Button>OK</Button></>} />
)

export default {
  tags: ['draft'],
  title: 'Content/Labels and actions',
  parameters: { layout: 'fullscreen' },
}
