<script setup lang="ts">
import { ref, computed, watch, nextTick, onMounted, onUnmounted } from 'vue'
import SvgIcon from './SvgIcon.vue'
import { useFocusTrap } from '../utils/a11y'

interface Props {
  visible: boolean
  title?: string
  message: string
  detail?: string
  icon?: 'info' | 'warning' | 'danger' | 'restore'
  confirmText?: string
  cancelText?: string
  isDanger?: boolean
  showCancel?: boolean
}

const props = withDefaults(defineProps<Props>(), {
  title: '确认操作',
  icon: 'info',
  confirmText: '确定',
  cancelText: '取消',
  isDanger: false,
  showCancel: true,
})

const emit = defineEmits<{
  (e: 'confirm'): void
  (e: 'cancel'): void
}>()

const boxRef = ref<HTMLElement | null>(null)
useFocusTrap(
  computed(() => props.visible),
  boxRef
)

watch(
  () => props.visible,
  (val) => {
    if (val) {
      nextTick(() => boxRef.value?.focus())
    }
  }
)

const handleGlobalKeydown = (e: KeyboardEvent) => {
  if (!props.visible) return
  if (e.key === 'Escape') {
    e.preventDefault()
    emit('cancel')
  }
}

onMounted(() => window.addEventListener('keydown', handleGlobalKeydown))
onUnmounted(() => window.removeEventListener('keydown', handleGlobalKeydown))
</script>

<template>
  <Teleport to="body">
    <div
      v-if="visible"
      class="confirm-modal-overlay"
      @click.self="emit('cancel')"
      @keydown.enter.prevent="emit('confirm')"
    >
      <div
        ref="boxRef"
        class="confirm-modal-box"
        role="dialog"
        aria-modal="true"
        aria-labelledby="confirm-modal-title"
        tabindex="-1"
      >
        <div class="confirm-header">
          <div class="confirm-icon-wrap" :class="`icon-${icon}`">
            <SvgIcon v-if="icon === 'danger' || icon === 'warning'" name="warning" :size="18" />
            <SvgIcon v-else-if="icon === 'restore'" name="restore" :size="18" />
            <SvgIcon v-else name="info" :size="18" />
          </div>
          <div class="confirm-title-area">
            <h3 id="confirm-modal-title" class="confirm-title">{{ title }}</h3>
            <p class="confirm-message">{{ message }}</p>
          </div>
        </div>

        <div v-if="detail" class="confirm-detail-box">
          <span>{{ detail }}</span>
        </div>

        <div class="confirm-actions">
          <button v-if="showCancel" class="btn btn-secondary" @click="emit('cancel')">
            {{ cancelText }}
          </button>
          <button
            class="btn"
            :class="isDanger ? 'btn-danger' : 'btn-primary'"
            data-autofocus
            @click="emit('confirm')"
          >
            {{ confirmText }}
          </button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.confirm-modal-overlay {
  position: fixed;
  inset: 0;
  z-index: 9999;
  background-color: rgba(0, 0, 0, 0.52);
  backdrop-filter: blur(2px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
}

.confirm-modal-box {
  width: 100%;
  max-width: 420px;
  background-color: #2c2c2c;
  border: 1px solid rgba(255, 255, 255, 0.09);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-dialog);
  padding: 24px;
  display: flex;
  flex-direction: column;
  gap: 16px;
  outline: none;
  animation: modalPop var(--duration-normal) var(--ease-standard);
}

@keyframes modalPop {
  from {
    opacity: 0;
    transform: scale(0.96) translateY(6px);
  }
  to {
    opacity: 1;
    transform: scale(1) translateY(0);
  }
}

.confirm-header {
  display: flex;
  align-items: flex-start;
  gap: 14px;
}

.confirm-icon-wrap {
  width: 36px;
  height: 36px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.icon-info {
  background-color: rgba(0, 120, 212, 0.15);
  color: var(--accent-light);
}

.icon-warning {
  background-color: rgba(255, 185, 0, 0.15);
  color: #ffb900;
}

.icon-danger {
  background-color: rgba(232, 17, 35, 0.15);
  color: #ff99a4;
}

.icon-restore {
  background-color: var(--status-success-fill);
  color: var(--level-success);
}

.confirm-title-area {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}

.confirm-title {
  font-size: 15px;
  font-weight: 600;
  color: var(--color-text);
}

.confirm-message {
  font-size: 13px;
  color: var(--color-text-secondary);
  line-height: 1.5;
  white-space: pre-line;
}

.confirm-detail-box {
  padding: 10px 12px;
  border-radius: var(--radius-control);
  background: var(--surface-2);
  border: 1px solid var(--border-color);
  font-size: 12px;
  color: var(--color-text-muted);
  white-space: pre-line;
  word-break: break-all;
}

.confirm-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 4px;
}
</style>
