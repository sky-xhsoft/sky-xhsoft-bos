import { ref } from 'vue'

// Record dialogs (list → detail) can be maximized. The choice is shared by all record
// dialogs and remembered per browser, so opening the next record keeps the same size.
const key = 'xhsky-record-dialog-max'
function read() {
  try {
    return localStorage.getItem(key) === '1'
  } catch {
    return false
  }
}
const maximized = ref(read())

export function useDialogMaximize() {
  function toggle() {
    maximized.value = !maximized.value
    try {
      if (maximized.value) localStorage.setItem(key, '1')
      else localStorage.removeItem(key)
    } catch {
      // Storage may be unavailable (private mode); the toggle still works for this page.
    }
  }
  return { maximized, toggle }
}
