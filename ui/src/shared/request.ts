export function csrfToken() {
  return document.querySelector<HTMLMetaElement>('meta[name="csrf-token"]')?.content ?? ''
}

export async function requestJSON<T>(url: string, method: string, body: unknown) {
  const token = csrfToken()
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
