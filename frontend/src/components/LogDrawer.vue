<script setup lang="ts">
import { ref, computed, watch, nextTick } from 'vue'
import type { LogEntry } from '../types'
import SvgIcon from './SvgIcon.vue'

const props = defineProps<{
  logs: LogEntry[]
}>()

const emit = defineEmits<{
  (e: 'clear'): void
}>()

const EXPAND_KEY = 'mc_log_drawer_expanded'
const TALL_KEY = 'mc_log_drawer_tall'

const isExpanded = ref(localStorage.getItem(EXPAND_KEY) === '1')
const isTall = ref(localStorage.getItem(TALL_KEY) === '1')
const logContainerRef = ref<HTMLElement | null>(null)
const filterMode = ref<'all' | 'issues'>('all')
const searchText = ref('')
const isCopied = ref(false)

const CATEGORY_LABELS: Record<string, string> = {
  scan: '扫描',
  backup: '备份',
  restore: '还原',
  migrate: '跨版本迁移',
  settings: '设置',
  explorer: '资源管理器',
}

const categoryLabel = (category?: string) => (category ? CATEGORY_LABELS[category] || category : '')

const toggleExpand = () => {
  isExpanded.value = !isExpanded.value
  localStorage.setItem(EXPAND_KEY, isExpanded.value ? '1' : '0')
  if (isExpanded.value) scrollToBottom()
}

const toggleTall = () => {
  if (!isExpanded.value) {
    isExpanded.value = true
    localStorage.setItem(EXPAND_KEY, '1')
  }
  isTall.value = !isTall.value
  localStorage.setItem(TALL_KEY, isTall.value ? '1' : '0')
  scrollToBottom()
}

const scrollToBottom = () => {
  nextTick(() => {
    if (logContainerRef.value) {
      logContainerRef.value.scrollTop = logContainerRef.value.scrollHeight
    }
  })
}

const filteredLogs = computed(() => {
  const kw = searchText.value.trim().toLowerCase()
  return props.logs.filter((entry) => {
    if (filterMode.value === 'issues' && entry.level !== 'warning' && entry.level !== 'error') {
      return false
    }
    if (!kw) return true
    return (
      entry.message.toLowerCase().includes(kw) ||
      (entry.target && entry.target.toLowerCase().includes(kw)) ||
      (entry.category && categoryLabel(entry.category).toLowerCase().includes(kw))
    )
  })
})

const handleCopyAllLogs = async () => {
  const source = filteredLogs.value.length > 0 ? filteredLogs.value : props.logs
  if (source.length === 0) return
  const fullText = source
    .map((e) => {
      const cat = e.category ? ` [${categoryLabel(e.category)}]` : ''
      const tgt = e.target ? ` (${e.target})` : ''
      return `[${e.timestamp}] [${e.level.toUpperCase()}]${cat}${tgt} ${e.message}`
    })
    .join('\n')
  try {
    await navigator.clipboard.writeText(fullText)
    isCopied.value = true
    setTimeout(() => {
      isCopied.value = false
    }, 1800)
  } catch {
    // ignore clipboard failures
  }
}

watch(
  () => props.logs.length,
  () => {
    if (isExpanded.value) scrollToBottom()
  }
)
</script>

<template>
  <aside class="log-drawer" :class="{ collapsed: !isExpanded, tall: isExpanded && isTall }">
    <div class="drawer-header" @click.self="toggleExpand">
      <div class="header-left" @click="toggleExpand">
        <SvgIcon name="terminal" :size="14" class="drawer-icon" />
        <h3 class="drawer-title">运行日志</h3>
        <span class="log-count-pill">
          <template v-if="filteredLogs.length !== logs.length">
            {{ filteredLogs.length }} / {{ logs.length }} 条
          </template>
          <template v-else>{{ logs.length }} 条</template>
        </span>
      </div>

      <div v-if="isExpanded" class="header-filters" @click.stop>
        <div class="filter-tabs" role="tablist" aria-label="日志筛选">
          <button
            class="filter-tab"
            :class="{ active: filterMode === 'all' }"
            @click="filterMode = 'all'"
          >
            全部
          </button>
          <button
            class="filter-tab"
            :class="{ active: filterMode === 'issues' }"
            @click="filterMode = 'issues'"
          >
            警告/错误
          </button>
        </div>

        <div class="search-box">
          <SvgIcon name="search" :size="12" class="search-icon" />
          <input
            v-model="searchText"
            type="text"
            class="search-input"
            placeholder="过滤日志内容..."
            aria-label="过滤运行日志"
          />
          <button
            v-if="searchText"
            class="search-clear"
            title="清除过滤"
            @click="searchText = ''"
          >
            <SvgIcon name="x" :size="11" />
          </button>
        </div>
      </div>

      <div class="header-actions" @click.stop>
        <button
          v-if="isExpanded"
          class="action-btn"
          :disabled="logs.length === 0"
          title="复制当前日志"
          @click="handleCopyAllLogs"
        >
          <SvgIcon :name="isCopied ? 'check' : 'copy'" :size="12" />
          <span>{{ isCopied ? '已复制' : '复制' }}</span>
        </button>

        <button
          v-if="isExpanded"
          class="action-btn clear-btn"
          :disabled="logs.length === 0"
          title="清空日志"
          @click="emit('clear')"
        >
          <SvgIcon name="trash" :size="12" />
          <span>清空</span>
        </button>

        <button
          v-if="isExpanded"
          class="action-btn"
          :title="isTall ? '恢复标准高度' : '展开更高视图'"
          @click="toggleTall"
        >
          <SvgIcon :name="isTall ? 'chevron-down' : 'chevron-up'" :size="12" />
          <span>{{ isTall ? '标准' : '加高' }}</span>
        </button>

        <button class="action-btn toggle-btn" @click="toggleExpand">
          <SvgIcon :name="isExpanded ? 'chevron-down' : 'chevron-up'" :size="12" />
          <span>{{ isExpanded ? '收起' : '展开' }}</span>
        </button>
      </div>
    </div>

    <div v-if="isExpanded" ref="logContainerRef" class="drawer-body">
      <div v-if="filteredLogs.length === 0" class="empty-logs">
        <span>{{ logs.length === 0 ? '暂无运行日志' : '没有匹配的日志记录' }}</span>
      </div>
      <div v-else class="log-list">
        <div v-for="entry in filteredLogs" :key="entry.id" class="log-row" :class="`level-${entry.level}`">
          <span class="log-time">{{ entry.timestamp }}</span>
          <span class="log-badge">{{ entry.level.toUpperCase() }}</span>
          <span v-if="entry.category" class="log-cat">{{ categoryLabel(entry.category) }}</span>
          <span class="log-message">{{ entry.message }}</span>
        </div>
      </div>
    </div>
  </aside>
</template>

<style scoped>
.log-drawer {
  display: flex;
  flex-direction: column;
  height: 196px;
  flex-shrink: 0;
  background-color: var(--bg-surface);
  border-top: 1px solid var(--border-color);
  transition: height var(--duration-normal) var(--ease-standard);
}

.log-drawer.collapsed {
  height: 36px;
}

.log-drawer.tall {
  height: 320px;
}

.drawer-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  height: 36px;
  padding: 0 16px;
  flex-shrink: 0;
  cursor: pointer;
}

.header-left {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.drawer-icon {
  color: var(--accent-light);
}

.drawer-title {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--color-text);
}

.log-count-pill {
  font-family: var(--font-mono);
  font-size: 11px;
  color: var(--color-text-muted);
  background: var(--bg-control);
  border: 1px solid var(--border-control);
  border-radius: var(--radius-pill);
  padding: 0 7px;
  line-height: 18px;
}

.header-filters {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 1;
  min-width: 0;
  max-width: 440px;
}

.filter-tabs {
  display: inline-flex;
  align-items: center;
  background-color: var(--bg-control);
  border: 1px solid var(--border-control);
  border-radius: var(--radius-sm);
  padding: 1px;
  flex-shrink: 0;
}

.filter-tab {
  height: 22px;
  padding: 0 8px;
  border: none;
  border-radius: var(--radius-xs);
  background: transparent;
  color: var(--color-text-secondary);
  font-size: 11px;
  cursor: pointer;
}

.filter-tab.active {
  background-color: var(--accent-subtle);
  color: var(--accent-light);
  font-weight: 600;
}

.search-box {
  position: relative;
  display: flex;
  align-items: center;
  flex: 1;
  min-width: 120px;
}

.search-icon {
  position: absolute;
  left: 7px;
  color: var(--color-text-muted);
}

.search-input {
  width: 100%;
  height: 24px;
  padding: 0 22px 0 24px;
  background-color: var(--bg-control);
  border: 1px solid var(--border-control);
  border-radius: var(--radius-sm);
  color: var(--color-text);
  font-size: 12px;
  outline: none;
}

.search-input:focus {
  border-color: var(--accent);
}

.search-clear {
  position: absolute;
  right: 4px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  border: none;
  background: transparent;
  color: var(--color-text-muted);
  cursor: pointer;
}

.header-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}

.action-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 24px;
  padding: 0 8px;
  background-color: var(--bg-control);
  border: 1px solid var(--border-control);
  border-radius: var(--radius-sm);
  color: var(--color-text-secondary);
  font-size: 12px;
  cursor: pointer;
  transition: var(--transition-fast);
}

.action-btn:hover:not(:disabled) {
  background-color: var(--bg-control-hover);
  color: var(--color-text);
  border-color: var(--border-control-hover);
}

.action-btn:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.clear-btn:hover:not(:disabled) {
  color: var(--level-error);
  border-color: var(--status-error-stroke);
  background-color: var(--status-error-fill);
}

.toggle-btn {
  color: var(--accent-light);
}

.drawer-body {
  flex: 1;
  overflow-y: auto;
  padding: 8px 16px;
  background-color: var(--bg-app-alt);
  font-family: var(--font-mono);
  font-size: 12px;
}

.empty-logs {
  display: flex;
  align-items: center;
  justify-content: center;
  height: 100%;
  color: var(--color-text-muted);
}

.log-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.log-row {
  display: flex;
  align-items: baseline;
  gap: 8px;
  line-height: 1.5;
  padding: 2px 4px;
  border-radius: var(--radius-xs);
}

.log-row:hover {
  background: rgba(255, 255, 255, 0.03);
}

.log-time {
  color: var(--color-text-muted);
  flex-shrink: 0;
  font-size: 11px;
}

.log-badge {
  font-size: 10.5px;
  font-weight: 600;
  padding: 0 5px;
  border-radius: var(--radius-xs);
  flex-shrink: 0;
}

.level-info .log-badge {
  color: var(--level-info);
  background: var(--tone-info-weak);
}

.level-success .log-badge {
  color: var(--level-success);
  background: var(--status-success-fill);
}

.level-warning .log-badge {
  color: var(--level-warning);
  background: var(--status-warning-fill);
}

.level-error .log-badge {
  color: var(--level-error);
  background: var(--status-error-fill);
}

.log-cat {
  font-family: var(--font-sans);
  font-size: 11px;
  color: var(--color-text-secondary);
  background: var(--bg-control);
  padding: 0 5px;
  border-radius: var(--radius-xs);
  flex-shrink: 0;
}

.log-message {
  color: var(--color-text-secondary);
  word-break: break-all;
}
</style>
