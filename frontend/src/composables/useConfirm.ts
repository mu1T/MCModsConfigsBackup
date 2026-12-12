import { ref } from 'vue'

export type ConfirmIcon = 'info' | 'warning' | 'danger' | 'restore'

export interface ConfirmState {
  visible: boolean
  title: string
  message: string
  detail: string
  icon: ConfirmIcon
  confirmText: string
  cancelText: string
  isDanger: boolean
  showCancel: boolean
  onConfirm?: () => void
  onCancel?: () => void
}

export type ConfirmOptions = Partial<ConfirmState> & {
  message: string
}

function blankState(): ConfirmState {
  return {
    visible: false,
    title: '',
    message: '',
    detail: '',
    icon: 'info',
    confirmText: '确定',
    cancelText: '取消',
    isDanger: false,
    showCancel: true,
  }
}

export function useConfirm() {
  const confirmState = ref<ConfirmState>(blankState())

  function showConfirm(opts: ConfirmOptions) {
    confirmState.value = {
      visible: true,
      title: opts.title || '确认操作',
      message: opts.message,
      detail: opts.detail || '',
      icon: opts.icon || 'info',
      confirmText: opts.confirmText || '确定',
      cancelText: opts.cancelText || '取消',
      isDanger: opts.isDanger ?? false,
      showCancel: opts.showCancel ?? true,
      onConfirm: opts.onConfirm,
      onCancel: opts.onCancel,
    }
  }

  function onConfirmModalConfirm() {
    const cb = confirmState.value.onConfirm
    confirmState.value.visible = false
    if (cb) cb()
  }

  function onConfirmModalCancel() {
    const cb = confirmState.value.onCancel
    confirmState.value.visible = false
    if (cb) cb()
  }

  return { confirmState, showConfirm, onConfirmModalConfirm, onConfirmModalCancel }
}
