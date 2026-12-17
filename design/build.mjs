process.argv.push('build', '--config-dir', 'storybook', '--disable-telemetry', '--output-dir', 'storybook-static')
await import('./node_modules/storybook/dist/bin/dispatcher.js')
