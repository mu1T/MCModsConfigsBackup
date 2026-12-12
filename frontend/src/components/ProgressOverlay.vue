<script setup lang="ts">
import { computed } from 'vue'
import SvgIcon from './SvgIcon.vue'

const props = withDefaults(
  defineProps<{
    visible: boolean
    title?: string
    text?: string
    showProgress?: boolean
    current?: number
    total?: number
    cancellable?: boolean
  }>(),
  {
    title: '正在处理',
    text: '请稍候...',
    showProgress: false,
    current: 0,
    total: 0,
    cancellable: false,
  }
)

const emit = defineEmits<{
  (e: 'cancel'): void
}>()

const percent = computed(() => {
  if (!props.total || props.total <= 0) return 0
  return Math.min(100, Math.round((props.current / props.total) * 100))
})
</script>

<template>
  <Teleport to="body">
    <div v-if="visible" class="progress-overlay" role="status" aria-live="polite">
      <div class="progress-dialog">
        <div class="progress-header">
          <div class="spinner-ring" />
          <div class="progress-title-wrap">
            <h3 class="progress-title">{{ title }}</h3>
            <span v-if="showProgress && total > 0" class="progress-percent mono-font">
              {{ current }} / {{ total }} ({{ percent }}%)
            </span>
          </div>
          <button
            v-if="cancellable"
            class="close-btn"
            title="取消当前任务"
            @click="emit('cancel')"
          >
            <SvgIcon name="close" :size="14" />
          </button>
        </div>

        <p class="progress-text mono-font">{{ text }}</p>

        <div v-if="showProgress" class="progress-track">
          <div class="progress-fill" :style="{ width: `${percent}%` }" />
        </div>

        <div v-if="cancellable" class="progress-footer">
          <button class="btn btn-secondary btn-sm" @click="emit('cancel')">取消备份</button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.progress-overlay {
  position: fixed;
  inset: 0;
  z-index: 9998;
  background-color: rgba(0, 0, 0, 0.56);
  backdrop-filter: blur(2px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
}

.progress-dialog {
  width: 100%;
  max-width: 400px;
  background-color: #2c2c2c;
  border: 1px solid rgba(255, 255, 255, 0.1);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-dialog);
  padding: 20px 22px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.progress-header {
  display: flex;
  align-items: center;
  gap: 12px;
}

.spinner-ring {
  width: 24px;
  height: 24px;
  border: 2.5px solid rgba(255, 255, 255, 0.14);
  border-top-color: var(--accent-light);
  border-radius: 50%;
  animation: winui-spin 0.85s linear infinite;
  flex-shrink: 0;
}

.progress-title-wrap {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
}

.progress-title {
  font-size: 14px;
  font-weight: 600;
  color: var(--color-text);
}

.progress-percent {
  font-size: 12px;
  color: var(--accent-light);
}

.close-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-muted);
  cursor: pointer;
}

.close-btn:hover {
  background: var(--bg-control-hover);
  color: var(--level-error);
}

.progress-text {
  font-size: 12px;
  color: var(--color-text-secondary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.progress-track {
  width: 100%;
  height: 6px;
  background: rgba(255, 255, 255, 0.08);
  border-radius: var(--radius-pill);
  overflow: hidden;
}

.progress-fill {
  height: 100%;
  background: var(--accent);
  border-radius: var(--radius-pill);
  transition: width 100ms ease;
}

.progress-footer {
  display: flex;
  justify-content: flex-end;
}
</style>
