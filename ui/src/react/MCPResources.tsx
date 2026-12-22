import { useId, useState } from 'react'

import { missingReads, type MCPResourceOption, type MCPResourcesProps } from '../shared/mcpSettings.ts'
import '../shared/mcpResources.css'
import { useLocale } from './locale.ts'

export function MCPResources({ options, state, select }: MCPResourcesProps) {
  const { t } = useLocale()
  const id = useId()
  return <fieldset className="flint-mcp-resources flint-field" disabled={state.busy}>
    <legend>{t('Resources')}</legend>
    <p aria-live="polite">{t('Read access · {count} of {total} resources', { count: state.resources.length, total: options.length })}</p>
    {options.map((item, index) => <div key={item.key}>
      <label><input type="checkbox" name="resources" value={item.key} checked={state.resources.includes(item.key)}
        onChange={event => select('resources', item.key, event.currentTarget.checked)} />{item.key}</label>
      {!!item.list?.length && <p className="flint-field-hint">{t('List fields')} · {item.list.join(', ')}</p>}
      {!!item.detail?.length && <p className="flint-field-hint">{t('Record fields')} · {item.detail.join(', ')}</p>}
      {!!item.filters?.length && <p className="flint-field-hint">{t('Filters')} · {item.filters.join(', ')}</p>}
      {!!item.sorts?.length && <p className="flint-field-hint">{t('Sort fields')} · {item.sorts.join(', ')}</p>}
      {state.resources.includes(item.key) && <div className="flint-mcp-grants">
        {!!item.summary?.length && <label>
          <input type="checkbox" name="summary" value={item.key} checked={state.summary.includes(item.key)}
            onChange={event => select('summary', item.key, event.currentTarget.checked)} />
          {t('Count matching rows and sum {fields}', { fields: item.summary.join(', ') })}
        </label>}
        {!!item.proposeCreate?.length && <>
          <label><input type="checkbox" name="proposeCreate" value={item.key} checked={state.proposeCreate.includes(item.key)}
            disabled={!!missingReads(item, state.resources).length}
            aria-describedby={missingReads(item, state.resources).length ? id + '-' + index : undefined}
            onChange={event => select('proposeCreate', item.key, event.currentTarget.checked)} />
            {t('Allow creation proposals for {resource} ({fields})', { resource: item.key, fields: item.proposeCreate.join(', ') })}
          </label>
          {state.proposeCreate.includes(item.key) && item.proposeCreate.map(field =>
            <div className="flint-mcp-mode" key={field}>
              <label>{t('Create with {field}', { field })}
                <select name={JSON.stringify([item.key, field, 'create'])} defaultValue="review">
                  {!item.requiredCreate?.includes(field) && <option value="none">{t('Exclude field')}</option>}
                  <option value="review">{t('Require approval')}</option>
                  {item.directCreate?.includes(field) && <option value="direct">{t('Write directly')}</option>}
                </select>
              </label>
            </div>)}
          {!!missingReads(item, state.resources).length && <p className="flint-field-hint" id={id + '-' + index}>
            {t('Select {resources} to allow creation proposals.', { resources: missingReads(item, state.resources).join(', ') })}
          </p>}
        </>}
        {!!item.proposeUpdate?.length && <label>
          <input type="checkbox" name="proposeUpdate" value={item.key} checked={state.proposeUpdate.includes(item.key)}
            onChange={event => select('proposeUpdate', item.key, event.currentTarget.checked)} />
          {t('Allow update proposals for {resource} ({fields})', { resource: item.key, fields: item.proposeUpdate.join(', ') })}
        </label>}
        {state.proposeUpdate.includes(item.key) && item.proposeUpdate?.map(field =>
          <FieldGrant key={field} item={item} field={field} />)}
      </div>}
    </div>)}
  </fieldset>
}

function FieldGrant({ item, field }: { item: MCPResourceOption, field: string }) {
  const { t } = useLocale()
  const [mode, setMode] = useState('review')
  return <div className="flint-mcp-mode">
    <label>{t('Access to {field}', { field })}
      <select name={JSON.stringify([item.key, field, 'mode'])} value={mode} onChange={e => setMode(e.currentTarget.value)}>
        <option value="none">{t('No updates')}</option>
        <option value="review">{t('Require approval')}</option>
        {item.directUpdate?.includes(field) && <option value="direct">{t('Write directly')}</option>}
      </select>
    </label>
    {mode !== 'none' && item.bulkUpdate?.includes(field) && <label>{t('Batch mode for {field}', { field })}
      <select name={JSON.stringify([item.key, field, 'batch'])}>
        <option value="single">{t('One record only')}</option>
        <option value="bulk">{t('Up to 100 records')}</option>
        {item.queueUpdate?.includes(field) && <option value="queue">{t('Allow background batches')}</option>}
      </select>
    </label>}
  </div>
}
