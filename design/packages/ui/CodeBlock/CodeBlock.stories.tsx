import React from 'react'
import { CodeBlock } from './CodeBlock'

export default { tags: ['experimental'], title: 'Components/Code block', component: CodeBlock }

export const Default = () => <CodeBlock language="typescript" code={'const attempt = 3\nconsole.log(attempt)'} />
