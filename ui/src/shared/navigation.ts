let restoreOnNextPage = false

export function closeNavigation(dialog: HTMLDialogElement | null, nextPage = false) {
  if (!dialog?.open) return
  restoreOnNextPage = nextPage
  dialog.close()
}

export function manageNavigation(dialog: HTMLDialogElement, trigger: HTMLButtonElement) {
  const desktop = window.matchMedia('(min-width: 47.001rem)')
  const focusTrigger = () => {
    if (!desktop.matches) trigger.focus()
  }
  const closeOnDesktop = () => {
    if (desktop.matches) closeNavigation(dialog)
  }
  if (restoreOnNextPage) {
    restoreOnNextPage = false
    focusTrigger()
  }
  dialog.addEventListener('close', focusTrigger)
  desktop.addEventListener('change', closeOnDesktop)
  return () => {
    dialog.removeEventListener('close', focusTrigger)
    desktop.removeEventListener('change', closeOnDesktop)
  }
}
