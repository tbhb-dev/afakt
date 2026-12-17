import React from 'react'
import { Pair } from './pair'
import { Button } from '../../components/button'
import { AccessibleIcon } from '../../components/utilities'

export const LinkText = () => (
  <Pair rule="Name the destination in the link"
    good={<a href="./?path=/docs/content-messages-alarms--docs">P1 High alarm</a>}
    bad={<a href="./?path=/docs/content-messages-alarms--docs">Click here</a>} />
)

export const AltText = () => (
  <Pair rule="Give the icon the action’s name"
    good={<><Button><AccessibleIcon label="Approve once for build 2"><span>✓</span></AccessibleIcon></Button>Approve once for build 2</>}
    bad={<><Button><AccessibleIcon label="Check mark"><span>✓</span></AccessibleIcon></Button>Check mark</>} />
)

export default {
  title: 'Content/Writing for accessibility',
  parameters: { layout: 'fullscreen' },
}
