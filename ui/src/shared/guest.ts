// Keep the server-owned form nodes (and their input state) intact. The root
// document also leaves them usable when scripts are unavailable.
export function mountGuestContent(outlet: HTMLElement) {
  const content = document.getElementById('flint-guest-content')
  if (content) outlet.appendChild(content)
}
