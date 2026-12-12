<script setup lang="ts">
import { computed } from 'vue'
import SvgIcon from './SvgIcon.vue'

const props = withDefaults(
  defineProps<{
    version?: string
    selectedVersion?: string
    modCount?: number
  }>(),
  {
    version: '',
    selectedVersion: '',
    modCount: 0,
  }
)

const displayVersion = computed(() => {
  const v = props.version.trim()
  if (!v) return ''
  if (/^v/i.test(v) || v.toLowerCase() === 'dev') return v
  return `v${v}`
})

const emit = defineEmits<{
  (e: 'open-settings'): void
}>()
</script>

<template>
  <header class="topbar">
    <div class="brand">
      <img src="/app_icon.ico" alt="" class="brand-app-icon" aria-hidden="true" />
      <span class="brand-title">Minecraft 个人配置备份工具</span>
      <span v-if="displayVersion" class="version-badge mono-font">{{ displayVersion }}</span>
    </div>

    <div class="status-section">
      <div v-if="selectedVersion" class="version-status-pill" :title="`当前选中版本: ${selectedVersion}`">
        <span class="status-dot" :class="{ active: modCount > 0 }" />
        <span class="status-text mono-font">{{ selectedVersion }}</span>
        <span v-if="modCount > 0" class="status-count">{{ modCount }} 模组</span>
      </div>

      <button
        class="settings-trigger-btn"
        title="软件设置（路径配置、备份优化选项）"
        aria-label="设置"
        @click="emit('open-settings')"
      >
        <SvgIcon name="settings" :size="15" />
        <span>设置</span>
      </button>
    </div>
  </header>
</template>

<style scoped>
.topbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  height: 48px;
  padding: 0 16px;
  background-color: var(--bg-app);
  border-bottom: 1px solid var(--border-color);
  flex-shrink: 0;
  z-index: 10;
}

.brand {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.brand-app-icon {
  width: 22px;
  height: 22px;
  border-radius: var(--radius-sm);
  object-fit: contain;
  flex-shrink: 0;
}

.brand-title {
  font-size: 13.5px;
  font-weight: 600;
  color: var(--color-text);
  white-space: nowrap;
}

.version-badge {
  font-size: 11.5px;
  color: var(--color-text-muted);
  background: var(--bg-control);
  padding: 1px 6px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border-control);
  flex-shrink: 0;
}

.status-section {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.version-status-pill {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  height: 28px;
  padding: 0 10px;
  background: var(--bg-control);
  border: 1px solid var(--border-control);
  border-radius: var(--radius-pill);
  color: var(--color-text-secondary);
  font-size: 12px;
}

.status-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background-color: var(--color-text-muted);
  flex-shrink: 0;
}

.status-dot.active {
  background-color: var(--level-success);
}

.status-count {
  color: var(--color-text-muted);
  font-size: 11.5px;
  padding-left: 6px;
  border-left: 1px solid var(--divider);
}

.settings-trigger-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 28px;
  padding: 0 10px;
  background: var(--bg-control);
  border: 1px solid var(--border-control);
  border-radius: var(--radius-pill);
  color: var(--color-text-secondary);
  font-family: var(--font-sans);
  font-size: 12px;
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-standard),
    border-color var(--duration-fast) var(--ease-standard),
    color var(--duration-fast) var(--ease-standard);
}

.settings-trigger-btn:hover {
  background: var(--bg-control-hover);
  border-color: var(--border-control-hover);
  color: var(--color-text);
}
</style>
