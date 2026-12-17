process.argv.push('--noEmit', '--emitDeclarationOnly', 'false')
await import('./node_modules/typescript/bin/tsc')
