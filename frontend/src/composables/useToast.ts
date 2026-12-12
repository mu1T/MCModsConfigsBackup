import { ref, onUnmounted } from 'vue'

export function useToast() {
  const errorMsg = ref('')
  const successMsg = ref('')
  let timer: ReturnType<typeof setTimeout> | null = null

  function clearTimer() {
    if (timer !== null) {
      clearTimeout(timer)
      timer = null
    }
  }

  function showMessage(msg: string, isError = false) {
    clearTimer()
    if (isError) {
      errorMsg.value = msg
      successMsg.value = ''
      return
    }
    successMsg.value = msg
    errorMsg.value = ''
    timer = setTimeout(() => {
      if (successMsg.value === msg) {
        successMsg.value = ''
      }
      timer = null
    }, 4000)
  }

  function clearToast() {
    clearTimer()
    errorMsg.value = ''
    successMsg.value = ''
  }

  onUnmounted(clearTimer)

  return { errorMsg, successMsg, showMessage, clearToast }
}
