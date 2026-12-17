import React from 'react'
import { Pair } from './pair'
import { Button } from '../../components/button'

export const BeforeAndAfter = () => (
  <Pair rule="Give a next step without blame"
    good={<>Use a filter to narrow the list.<Button>Open</Button></>}
    bad={<>You forgot to use a filter<Button>Open</Button></>} />
)

export default {
  title: 'Content/Inclusive language',
  parameters: { layout: 'fullscreen' },
}
