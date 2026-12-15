// Resolve selected IDs together, independently of the current search results.
export function resolveInstructors(endpoint: string) {
  return async (ids: string[], signal: AbortSignal): Promise<{ value: string, label: string }[]> => {
    const url = new URL(endpoint, location.href)
    for (const id of ids) url.searchParams.append('id', id)
    const response = await fetch(url, { signal, redirect: 'error', headers: { Accept: 'application/json' } })
    if (!response.ok) throw new Error('Instructor lookup failed')
    return (await response.json()).choices
  }
}
