import { spawnSync } from 'node:child_process'
import { randomUUID } from 'node:crypto'
import { rmSync, statSync, writeFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, join, resolve } from 'node:path'
import { parseArgs } from 'node:util'
import { createBuilder, createIdResolver } from 'vite'

const { values } = parseArgs({ options: {
  project: { type: 'string', short: 'p', default: 'tsconfig.json' },
  config: { type: 'string' },
  mode: { type: 'string' },
} })
const project = statSync(values.project).isDirectory()
  ? resolve(values.project, 'tsconfig.json')
  : resolve(values.project)
const directory = dirname(project)

// Load the application's actual build config, including aliases and async
// registrations. Creating the builder does not build or empty the output.
const builder = await createBuilder({ configFile: values.config, mode: values.mode }, null)
const environment = builder.environments.client
const registry = environment.plugins.find(plugin => plugin.name === 'flint-registry')?.api
if (!registry?.componentImports) throw new Error('Expected flintBuild() from the current Flint SDK in the Vite config')
const resolveId = createIdResolver(environment.config)
const importer = join(environment.config.root, 'app.ts')
const require = createRequire(resolve('package.json'))
const compiler = require.resolve(registry.client === 'vue' ? 'vue-tsc/bin/vue-tsc.js' : 'typescript/bin/tsc')

// Ask the same compiler for the project's own roots, including Vue SFCs.
// An explicit files list keeps unrelated packages out of the program.
const original = spawnSync(process.execPath, [compiler, '--showConfig', '-p', project], {
  encoding: 'utf8', maxBuffer: 16 * 1024 * 1024, stdio: ['ignore', 'pipe', 'inherit'],
})
if (original.error) throw original.error
if (original.status !== 0) {
  process.stderr.write(original.stdout)
  process.exit(original.status ?? 1)
}
const config = JSON.parse(original.stdout)
const files = new Set((config.files ?? []).map(file => resolve(directory, file)))
for (const specifier of registry.componentImports()) {
  const file = await resolveId(environment, specifier, importer)
  if (!file) throw new Error('Cannot resolve Flint component ' + specifier)
  files.add(file)
}

// Keep relative paths, project references and type lookup in the host directory.
const temporary = join(directory, '.flint-typecheck-' + randomUUID() + '.json')
// Never write the application's incremental cache with this expanded file set.
const incremental = config.compilerOptions?.incremental || config.compilerOptions?.composite
const tsBuildInfoFile = temporary + '.tsbuildinfo'
writeFileSync(temporary, JSON.stringify({
  extends: project, files: [...files].sort(), include: [], references: config.references,
  // This pass always checks types and never emits JS. A build's rootDir may
  // contain only src/, whereas the explicit package roots live alongside it.
  compilerOptions: { noCheck: false, rootDir: null, tsBuildInfoFile: incremental ? tsBuildInfoFile : undefined },
}), { flag: 'wx' })
try {
  const check = spawnSync(process.execPath, [compiler, '--noEmit', '-p', temporary], { stdio: 'inherit' })
  if (check.error) throw check.error
  process.exitCode = check.status ?? 1
} finally {
  rmSync(temporary, { force: true })
  if (incremental) rmSync(tsBuildInfoFile, { force: true })
}
