import { Extension } from '@tiptap/core'
import { history, redo, undo } from '@tiptap/pm/history'

export const EditHistory = Extension.create({
  name: 'flintEditHistory',
  addProseMirrorPlugins: () => [history()],
  addKeyboardShortcuts() {
    const run = (action: typeof undo) => this.editor.isEditable && action(this.editor.state, this.editor.view.dispatch)
    return { 'Mod-z': () => run(undo), 'Shift-Mod-z': () => run(redo), 'Mod-y': () => run(redo) }
  },
})
