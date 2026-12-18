import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdtempSync, readFileSync, writeFileSync } from 'node:fs'

// Run inside a disposable installation. Neither the source packages nor
// their archives are edited. An unrelated dependency must stay out of scope.
const [output, client] = process.argv.slice(2)
process.chdir(output)
const unrelated = mkdtempSync('node_modules/@example/unrelated-')
const mistake = 'const badProp: string = 123\n'
writeFileSync(unrelated + '/ignored.ts', mistake)

const extension = client === 'react' ? 'tsx' : 'vue'
const files = [
  `node_modules/@example/flint-catalog/${client}/Desk.${extension}`,
  `node_modules/@example/flint-catalog/${client}/Code.${extension}`,
  `node_modules/@example/flint-catalog/${client}/Tags.${extension}`,
  `node_modules/@example/flint-catalog-hints/Guide.${extension}`,
  `node_modules/@example/flint-catalog-hints/Hint.${extension}`,
  `LocalCode.${extension}`,
  'app.ts',
  'contracts.ts',
]
const originals = new Map(files.map(file => [file, readFileSync(file, 'utf8')]))
try {
  for (const [file, source] of originals) {
    const broken = file.endsWith('.vue')
      ? source.replace('</script>', mistake + '</script>')
      : source + '\n' + mistake
    assert.notEqual(broken, source, file)
    writeFileSync(file, broken)
  }
  const result = spawnSync('npm', ['run', 'typecheck:extensions'], { encoding: 'utf8' })
  if (result.error) throw result.error
  const report = result.stdout + result.stderr
  assert.ok(result.status > 0, 'Broken extension typecheck must exit with an error\n' + report)
  assert.ok(!report.includes('ignored.ts'), 'Excluded files reached the typechecker\n' + report)
  const errors = report.split('\n').filter(line => line.includes('error TS2322:'))
  for (const file of files) {
    const error = errors.find(line => line.startsWith(file + '('))
    assert.ok(error, `Missing TS2322 for ${file}\n${report}`)
    console.log('Expected diagnostic:', error)
  }
} finally {
  for (const [file, source] of originals) writeFileSync(file, source)
}
