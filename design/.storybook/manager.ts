import '../_lib/fonts.css'
import { create } from 'storybook/theming'
import { addons } from 'storybook/manager-api'
import { themes } from 'storybook/theming'
addons.setConfig({ theme: create({ base: 'dark', fontBase: "'Chivo Variable', system-ui, sans-serif", fontCode: "'Chivo Mono Variable', ui-monospace, monospace" }) })
