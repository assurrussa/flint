import { useState } from 'react'

import { groupSelection, permissionGroups, selectedChoices, visibleChoices, withChoices } from '../shared/accessPermissions.ts'
import { useLocale } from './locale.ts'

export function RolePermissions({ permissions, saved }: { permissions: string[]; saved: string[] }) {
  const { t } = useLocale()
  const [selected, setSelected] = useState(() => selectedChoices(permissions, saved))
  const [search, setSearch] = useState('')
  const groups = permissionGroups(permissions, t).map(group => ({
    group, visible: visibleChoices(group, search), ...groupSelection(group, selected),
  })).filter(({ visible }) => visible.length)
  return (
    <fieldset className="flint-permissions">
      <legend>{t('Permissions')}</legend>
      {permissions.length ? <>
        <div className="flint-permissions-toolbar">
          <div className="flint-field">
            <label htmlFor="access-permission-search">{t('Find a permission')}</label>
            <input type="search" id="access-permission-search" value={search} onChange={e => setSearch(e.currentTarget.value)}
              onKeyDown={e => { if (e.key === 'Enter') e.preventDefault() }} />
          </div>
          <span role="status" className="flint-permission-total">{t('{selected} of {total} selected', { selected: selected.size, total: permissions.length })}</span>
        </div>
        {!groups.length && <p>{t('No matching permissions. Your selection is unchanged.')}</p>}
        {groups.some(({ group, visible }) => group.choices.length !== visible.length) &&
          <small>{t('Clear the search to select an entire group.')}</small>}
        {groups.map(({ group, visible, count, state }) => (
          <div className="flint-permission-group" key={group.key} data-selection={state}>
            <div className="flint-permission-header">
              <label>
                <input type="checkbox" checked={state === 'all'} ref={el => { if (el) el.indeterminate = state === 'partial' }}
                  disabled={visible.length !== group.choices.length}
                  onChange={e => setSelected(withChoices(selected, group.choices.map(c => c.key), e.currentTarget.checked))} />
                <strong>{group.label}</strong>
              </label>
              <span className="flint-permission-count">{t('{selected} of {total} selected', { selected: count, total: group.choices.length })}</span>
            </div>
            <div className="flint-permission-choices">
              {visible.map(({ key, label }) => <label key={key}>
                <input type="checkbox" checked={selected.has(key)}
                  onChange={e => setSelected(withChoices(selected, [key], e.currentTarget.checked))} />
                <span>{label}<code>{key}</code></span>
              </label>)}
            </div>
          </div>
        ))}
      </> : <p>{t('No permissions.')}</p>}
      {Array.from(selected, key => <input key={key} type="hidden" name="permission" value={key} />)}
    </fieldset>
  )
}
