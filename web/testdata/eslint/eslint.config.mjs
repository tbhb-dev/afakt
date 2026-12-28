// The rules of ../../eslint.config.mjs over planted files. A processor turns each result
// around: a line that ends in "refused: RULE" needs that error, and no other line has one.
import config from '../../eslint.config.mjs'

const marked = new Map()
const refusals = {
  preprocess(text, file) {
    const want = text.split('\n').flatMap((line, at) => {
      const rule = /\/\/ refused: (\S+)$/.exec(line)
      return rule ? [`${String(at + 1)} ${rule[1]}`] : []
    })
    marked.set(file, want)
    return [text]
  },
  postprocess([messages], file) {
    const want = marked.get(file)
    const got = messages.map(({ line, ruleId }) => `${String(line)} ${ruleId ?? 'comment'}`)
    const wrong = [
      ...want.filter((one) => !got.includes(one)).map((one) => `not refused: ${one}`),
      ...got.filter((one) => !want.includes(one)).map((one) => `refused without a mark: ${one}`),
      ...(want.length === 0 ? ['no line is marked'] : []),
    ]
    return wrong.map((message) => ({ line: 1, column: 1, severity: 2, ruleId: 'planted', message }))
  },
}

export default [...config, { files: ['src/**'], processor: refusals }]
