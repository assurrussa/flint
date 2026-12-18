// The same small host runs against each revision's controls and workspace helpers.
import { createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { h, render } from 'vue'
import { columns, rows } from '/testdata/datagrid/data.ts'
import { readGridWorkspace, saveGridWorkspace } from './src/shared/gridViews.ts'

const react = location.search === '?react'
const { DataGrid, GridLayoutEditor } = react
  ? await import('./src/datagrid/react/DataGrid.tsx')
  : await import('./src/datagrid/vue/index.ts')
const node = react ? createElement : h
const container = document.getElementById('root')
const root = react && createRoot(container)
const props = { workspace: await (await fetch('/workspace')).json() }
const prefs = readGridWorkspace(props, 'directory') ?? { layout: {}, narrowMode: 'table' }

function draw() {
  const controls = {
    columns, layout: prefs.layout,
    onLayoutChange(layout) { prefs.layout = layout; draw() },
  }
  const view = node('main', null,
    node(GridLayoutEditor, controls),
    node(DataGrid, {
      ...controls, rows, label: 'Directory', emptyLabel: 'No rows', summaryFields: ['name', 'team'],
      narrowMode: prefs.narrowMode,
      onNarrowModeChange(mode) { prefs.narrowMode = mode; draw() },
    }),
  )
  if (react) root.render(view)
  else render(view, container)
}

draw()
document.querySelector('button#save').onclick = async () => {
  await saveGridWorkspace(props, 'directory', prefs)
  document.querySelector('output').textContent = 'Saved'
}
