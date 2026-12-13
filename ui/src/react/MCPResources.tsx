import { missingReads, type MCPResourcesProps } from '../shared/mcpSettings.ts'
import { useLocale } from './locale.ts'

export function MCPResources({ options, state, select }: MCPResourcesProps) {
  const { t } = useLocale()
  return <fieldset className="flint-mcp-resources flint-field" disabled={state.busy}>
    <legend>{t('Resources')}</legend>
    {options.map(item => <div key={item.key}>
      <label><input type="checkbox" name="resources" value={item.key} checked={state.resources.includes(item.key)}
        onChange={event => select('resources', item.key, event.currentTarget.checked)} />{item.key}</label>
      {!!item.list?.length && <p className="flint-field-hint">{t('List fields')} · {item.list.join(', ')}</p>}
      {!!item.detail?.length && <p className="flint-field-hint">{t('Record fields')} · {item.detail.join(', ')}</p>}
      {!!item.filters?.length && <p className="flint-field-hint">{t('Filters')} · {item.filters.join(', ')}</p>}
      {!!item.sorts?.length && <p className="flint-field-hint">{t('Sort fields')} · {item.sorts.join(', ')}</p>}
      {state.resources.includes(item.key) && <div className="flint-mcp-grants">
        {!!item.proposeCreate?.length && <>
          <label><input type="checkbox" name="proposeCreate" value={item.key} checked={state.proposeCreate.includes(item.key)}
            disabled={!!missingReads(item, state.resources).length}
            onChange={event => select('proposeCreate', item.key, event.currentTarget.checked)} />
            {t('Allow creation proposals for {resource} ({fields})', { resource: item.key, fields: item.proposeCreate.join(', ') })}
          </label>
          {!!missingReads(item, state.resources).length && <p className="flint-field-hint">
            {t('Select {resources} to allow creation proposals.', { resources: missingReads(item, state.resources).join(', ') })}
          </p>}
        </>}
        {!!item.proposeUpdate?.length && <label>
          <input type="checkbox" name="proposeUpdate" value={item.key} checked={state.proposeUpdate.includes(item.key)}
            onChange={event => select('proposeUpdate', item.key, event.currentTarget.checked)} />
          {t('Allow update proposals for {resource} ({fields})', { resource: item.key, fields: item.proposeUpdate.join(', ') })}
        </label>}
      </div>}
    </div>)}
  </fieldset>
}
