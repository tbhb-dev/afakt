import { create } from 'storybook/theming'
import { addons } from 'storybook/manager-api'
addons.setConfig({ theme: create({ base: 'dark', fontBase: "'IBM Plex Sans', system-ui, sans-serif", fontCode: "'IBM Plex Mono', ui-monospace, monospace" }) })
