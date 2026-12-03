export async function requestJSON<T>(url: string, method: string, body: unknown) {
  const token = document.querySelector<HTMLMetaElement>('meta[name="csrf-token"]')?.content ?? ''
  const response = await fetch(url, {
    method,
    headers: {
      Accept: 'application/json',
      'Content-Type': 'application/json',
      'X-CSRF-TOKEN': token,
    },
    body: JSON.stringify(body),
  })
  const expectsJSON = response.headers.get('content-type')?.includes('application/json')
  const data: Partial<T> = expectsJSON ? await response.json() : {}
  return { response, data }
}
