<script setup lang="ts">
import { ref, computed, watch, nextTick, onMounted, onUnmounted } from 'vue'
import type { ConfigFileEntry, ConfigTextContent, ModInfo } from '../types'
import SvgIcon from './SvgIcon.vue'
import { useFocusTrap } from '../utils/a11y'
import { formatFormatBadge, highlightLine } from '../utils/highlight'
import { listConfigFiles, locateModFile, readConfigTextFile } from '../utils/wails'

const props = defineProps<{
  visible: boolean
  mod: ModInfo | null
  initialRelPath?: string
  directFile?: {
    title: string
    fullPath: string
    relPath: string
  } | null
}>()

const emit = defineEmits<{
  (e: 'close'): void
}>()

const boxRef = ref<HTMLElement | null>(null)
const codeScrollRef = ref<HTMLElement | null>(null)
const searchInputRef = ref<HTMLInputElement | null>(null)

useFocusTrap(
  computed(() => props.visible),
  boxRef
)

const files = ref<ConfigFileEntry[]>([])
const filesLoading = ref(false)
const fileFilter = ref('')
const activeFile = ref<ConfigFileEntry | null>(null)

const contentData = ref<ConfigTextContent | null>(null)
const contentLoading = ref(false)
const loadError = ref('')

const searchKeyword = ref('')
const currentMatchIdx = ref(0)
const wordWrap = ref(false)
const prettyJson = ref(false)
const copied = ref(false)

const filteredFiles = computed(() => {
  const kw = fileFilter.value.trim().toLowerCase()
  if (!kw) return files.value
  return files.value.filter(
    (f) => f.name.toLowerCase().includes(kw) || f.rel_path.toLowerCase().includes(kw)
  )
})

const showSidebar = computed(() => files.value.length > 1)

const isJsonFile = computed(() => {
  const ext = (contentData.value?.ext || '').toLowerCase()
  return ext === '.json' || ext === '.mcmeta'
})

const displayedText = computed(() => {
  const raw = contentData.value?.content || ''
  if (!raw) return ''
  if (prettyJson.value && isJsonFile.value) {
    try {
      return JSON.stringify(JSON.parse(raw), null, 2)
    } catch {
      return raw
    }
  }
  return raw
})

const rawLines = computed(() => {
  if (!displayedText.value) return []
  return displayedText.value.split('\n')
})

const matchingLineIndices = computed(() => {
  const kw = searchKeyword.value.trim().toLowerCase()
  if (!kw) return []
  const indices: number[] = []
  rawLines.value.forEach((line, idx) => {
    if (line.toLowerCase().includes(kw)) {
      indices.push(idx)
    }
  })
  return indices
})

const highlightedLines = computed(() => {
  const ext = contentData.value?.ext || ''
  const kw = searchKeyword.value.trim()
  return rawLines.value.map((line) => highlightLine(line, ext, kw))
})

const formatBytes = (bytes: number) => {
  if (!bytes || bytes <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB']
  const i = Math.min(units.length - 1, Math.floor(Math.log(bytes) / Math.log(1024)))
  const val = bytes / Math.pow(1024, i)
  return `${val >= 100 || i === 0 ? Math.round(val) : val.toFixed(1)} ${units[i]}`
}

const loadFileContent = async (entry: ConfigFileEntry) => {
  activeFile.value = entry
  contentLoading.value = true
  loadError.value = ''
  prettyJson.value = false
  currentMatchIdx.value = 0

  try {
    contentData.value = await readConfigTextFile(entry.full_path)
    await nextTick()
    if (codeScrollRef.value) {
      codeScrollRef.value.scrollTop = 0
      codeScrollRef.value.scrollLeft = 0
    }
  } catch (e: any) {
    contentData.value = null
    loadError.value = e?.message || String(e)
  } finally {
    contentLoading.value = false
  }
}

const initViewer = async () => {
  if (!props.visible || (!props.mod && !props.directFile)) return
  files.value = []
  activeFile.value = null
  contentData.value = null
  loadError.value = ''
  fileFilter.value = ''
  searchKeyword.value = ''
  filesLoading.value = true

  try {
    if (props.directFile) {
      const name = props.directFile.fullPath.split(/[\\/]/).pop() || props.directFile.relPath
      const dotIdx = name.lastIndexOf('.')
      const ext = dotIdx >= 0 ? name.slice(dotIdx).toLowerCase() : '.txt'
      const single: ConfigFileEntry = {
        name,
        rel_path: props.directFile.relPath,
        full_path: props.directFile.fullPath,
        size: 0,
        ext,
        is_text: true,
      }
      files.value = [single]
      await loadFileContent(single)
      return
    }

    const relPaths = props.mod!.configs || []
    const list = await listConfigFiles(props.mod!.config_dir, relPaths)
    files.value = list

    if (list.length === 0) {
      loadError.value = '该模组关联的配置路径下未找到可查看的文件'
      return
    }

    // Pick initial file matching initialRelPath if provided, else first text file
    let target: ConfigFileEntry | undefined
    if (props.initialRelPath) {
      const cleanInit = props.initialRelPath.replace(/^(\.\.\/)+/, '').toLowerCase()
      target =
        list.find((f) => f.rel_path.toLowerCase() === cleanInit) ||
        list.find((f) => f.rel_path.toLowerCase().startsWith(cleanInit + '/') && f.is_text) ||
        list.find((f) => f.rel_path.toLowerCase().startsWith(cleanInit))
    }
    if (!target) {
      target = list.find((f) => f.is_text) || list[0]
    }
    await loadFileContent(target)
  } catch (e: any) {
    loadError.value = e?.message || String(e)
  } finally {
    filesLoading.value = false
  }
}

watch(
  () => [props.visible, props.mod?.id, props.initialRelPath, props.directFile?.fullPath],
  ([vis]) => {
    if (vis) {
      void initViewer()
    }
  }
)

watch(searchKeyword, () => {
  currentMatchIdx.value = 0
  if (matchingLineIndices.value.length > 0) {
    scrollToLine(matchingLineIndices.value[0])
  }
})

const scrollToLine = (lineIdx: number) => {
  nextTick(() => {
    const row = codeScrollRef.value?.querySelector<HTMLElement>(`[data-line="${lineIdx}"]`)
    row?.scrollIntoView({ block: 'center', behavior: 'smooth' })
  })
}

const jumpMatch = (delta: number) => {
  const total = matchingLineIndices.value.length
  if (total === 0) return
  currentMatchIdx.value = (currentMatchIdx.value + delta + total) % total
  scrollToLine(matchingLineIndices.value[currentMatchIdx.value])
}

const handleCopyAll = async () => {
  if (!displayedText.value) return
  try {
    await navigator.clipboard.writeText(displayedText.value)
    copied.value = true
    setTimeout(() => {
      copied.value = false
    }, 1800)
  } catch {
    // ignore
  }
}

const handleRevealFile = async () => {
  if (!activeFile.value) return
  await locateModFile(activeFile.value.full_path)
}

const onKeydown = (e: KeyboardEvent) => {
  if (!props.visible) return
  if (e.key === 'Escape') {
    e.preventDefault()
    emit('close')
  } else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'f') {
    e.preventDefault()
    searchInputRef.value?.focus()
    searchInputRef.value?.select()
  }
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onUnmounted(() => window.removeEventListener('keydown', onKeydown))
</script>

<template>
  <Teleport to="body">
    <div v-if="visible && (mod || directFile)" class="viewer-overlay" @click.self="emit('close')">
      <div
        ref="boxRef"
        class="viewer-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="viewer-title"
        tabindex="-1"
      >
        <!-- Header -->
        <div class="viewer-header">
          <div class="header-left">
            <SvgIcon name="file-text" :size="16" class="header-icon" />
            <div class="header-titles">
              <div class="title-row">
                <h3 id="viewer-title" class="modal-title">{{ directFile ? directFile.title : mod?.name }}</h3>
                <span v-if="activeFile" class="format-badge mono-font">
                  {{ formatFormatBadge(activeFile.ext) }}
                </span>
                <span v-if="contentData && !contentData.is_binary" class="meta-pill mono-font">
                  {{ rawLines.length }} 行 · {{ formatBytes(contentData.size) }}
                </span>
              </div>
              <span v-if="activeFile" class="file-path mono-font" :title="activeFile.full_path">
                {{ activeFile.rel_path }}
              </span>
            </div>
          </div>

          <div class="header-actions">
            <button
              v-if="isJsonFile && contentData && !contentData.is_binary"
              class="btn btn-secondary btn-sm"
              :class="{ 'is-active-toggle': prettyJson }"
              title="切换 JSON 格式化显示"
              @click="prettyJson = !prettyJson"
            >
              <SvgIcon name="code" :size="13" />
              <span>{{ prettyJson ? '原始文本' : '格式化 JSON' }}</span>
            </button>

            <button
              class="btn btn-secondary btn-sm"
              :class="{ 'is-active-toggle': wordWrap }"
              title="切换自动换行"
              @click="wordWrap = !wordWrap"
            >
              <SvgIcon name="wrap-text" :size="13" />
              <span>换行</span>
            </button>

            <button
              class="btn btn-secondary btn-sm"
              :disabled="!displayedText"
              title="复制当前文件内容"
              @click="handleCopyAll"
            >
              <SvgIcon :name="copied ? 'check' : 'copy'" :size="13" />
              <span>{{ copied ? '已复制' : '复制' }}</span>
            </button>

            <button
              class="btn btn-secondary btn-sm"
              :disabled="!activeFile"
              title="在资源管理器中定位该文件"
              @click="handleRevealFile"
            >
              <SvgIcon name="folder" :size="13" />
              <span>定位</span>
            </button>

            <button class="icon-close-btn" title="关闭 (Esc)" @click="emit('close')">
              <SvgIcon name="close" :size="14" />
            </button>
          </div>
        </div>

        <!-- Body -->
        <div class="viewer-body">
          <!-- Left File Sidebar (only when multiple files exist) -->
          <aside v-if="showSidebar" class="viewer-sidebar">
            <div class="sidebar-search">
              <SvgIcon name="search" :size="12" class="sidebar-search-icon" />
              <input
                v-model="fileFilter"
                type="text"
                class="sidebar-search-input"
                placeholder="筛选文件..."
              />
            </div>
            <div class="sidebar-file-list">
              <button
                v-for="f in filteredFiles"
                :key="f.full_path"
                class="sidebar-file-item"
                :class="{ active: activeFile?.full_path === f.full_path, 'non-text': !f.is_text }"
                :title="f.rel_path"
                @click="loadFileContent(f)"
              >
                <SvgIcon name="file-text" :size="13" class="file-item-icon" />
                <div class="file-item-info">
                  <span class="file-item-name mono-font">{{ f.name }}</span>
                  <span class="file-item-meta mono-font">{{ formatBytes(f.size) }}</span>
                </div>
              </button>
            </div>
          </aside>

          <!-- Right Code Pane -->
          <div class="viewer-main">
            <!-- In-file Search Bar -->
            <div v-if="contentData && !contentData.is_binary" class="code-toolbar">
              <div class="code-search-box">
                <SvgIcon name="search" :size="13" class="code-search-icon" />
                <input
                  ref="searchInputRef"
                  v-model="searchKeyword"
                  type="text"
                  class="code-search-input"
                  placeholder="在文件中查找 (Ctrl+F)..."
                  @keydown.enter.prevent="jumpMatch(1)"
                />
                <span v-if="searchKeyword.trim()" class="match-counter mono-font">
                  {{ matchingLineIndices.length > 0 ? `${currentMatchIdx + 1}/${matchingLineIndices.length}` : '0/0' }}
                </span>
                <button
                  v-if="matchingLineIndices.length > 1"
                  class="match-nav-btn"
                  title="上一处"
                  @click="jumpMatch(-1)"
                >
                  <SvgIcon name="chevron-up" :size="12" />
                </button>
                <button
                  v-if="matchingLineIndices.length > 1"
                  class="match-nav-btn"
                  title="下一处"
                  @click="jumpMatch(1)"
                >
                  <SvgIcon name="chevron-down" :size="12" />
                </button>
                <button
                  v-if="searchKeyword"
                  class="match-nav-btn"
                  title="清除查找"
                  @click="searchKeyword = ''"
                >
                  <SvgIcon name="close" :size="11" />
                </button>
              </div>

              <span v-if="contentData.truncated" class="truncated-pill">
                文件超过 2 MB，仅预览前 2 MB 内容
              </span>
            </div>

            <!-- Content States -->
            <div v-if="filesLoading || contentLoading" class="viewer-state">
              <span class="spinner-small" />
              <span>正在加载文件内容...</span>
            </div>

            <div v-else-if="loadError" class="viewer-state error">
              <SvgIcon name="alert-triangle" :size="20" />
              <span>{{ loadError }}</span>
            </div>

            <div v-else-if="contentData?.is_binary" class="viewer-state">
              <SvgIcon name="info" :size="22" />
              <p class="state-title">该文件为二进制格式，不支持文本预览</p>
              <p class="state-sub mono-font">{{ activeFile?.rel_path }} ({{ formatBytes(contentData.size) }})</p>
              <button class="btn btn-secondary btn-sm" @click="handleRevealFile">
                <SvgIcon name="folder" :size="13" />
                <span>在资源管理器中查看</span>
              </button>
            </div>

            <div v-else-if="contentData && rawLines.length === 0" class="viewer-state">
              <span>文件内容为空</span>
            </div>

            <div
              v-else-if="contentData"
              ref="codeScrollRef"
              class="code-scroll"
              :class="{ 'word-wrap': wordWrap }"
            >
              <div class="code-table mono-font">
                <div
                  v-for="(html, idx) in highlightedLines"
                  :key="idx"
                  :data-line="idx"
                  class="code-line"
                  :class="{
                    'is-active-match':
                      matchingLineIndices.length > 0 && matchingLineIndices[currentMatchIdx] === idx,
                  }"
                >
                  <span class="line-num">{{ idx + 1 }}</span>
                  <span class="line-text" v-html="html || '&nbsp;'" />
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.viewer-overlay {
  position: fixed;
  inset: 0;
  z-index: 9994;
  background-color: rgba(0, 0, 0, 0.58);
  backdrop-filter: blur(2px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: clamp(16px, 2.5vh, 32px) clamp(16px, 3vw, 48px);
}

.viewer-dialog {
  width: 100%;
  height: 100%;
  min-width: 0;
  min-height: 0;
  background-color: #272727;
  border: 1px solid rgba(255, 255, 255, 0.1);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-dialog);
  display: flex;
  flex-direction: column;
  overflow: hidden;
  outline: none;
}

.viewer-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 16px;
  background-color: #2b2b2b;
  border-bottom: 1px solid var(--border-color);
  flex-shrink: 0;
}

.header-left {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
  flex: 1;
}

.header-icon {
  color: var(--accent-light);
}

.header-titles {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.title-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.format-badge {
  font-size: 10.5px;
  font-weight: 600;
  padding: 1px 6px;
  border-radius: var(--radius-sm);
  background: var(--accent-subtle);
  border: 1px solid rgba(0, 120, 212, 0.4);
  color: var(--accent-light);
}

.meta-pill {
  font-size: 11px;
  color: var(--color-text-muted);
}

.file-path {
  font-size: 11.5px;
  color: var(--color-text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.header-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}

.is-active-toggle {
  background-color: var(--accent-subtle);
  border-color: rgba(0, 120, 212, 0.45);
  color: var(--accent-light);
}

.icon-close-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-muted);
  cursor: pointer;
}

.icon-close-btn:hover {
  background: var(--bg-control-hover);
  color: var(--color-text);
}

/* ---- Body ---- */
.viewer-body {
  flex: 1;
  min-height: 0;
  display: flex;
  overflow: hidden;
}

.viewer-sidebar {
  width: clamp(220px, 18vw, 320px);
  flex-shrink: 0;
  background-color: #232323;
  border-right: 1px solid var(--border-color);
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.sidebar-search {
  position: relative;
  display: flex;
  align-items: center;
  padding: 8px;
  border-bottom: 1px solid var(--border-color);
}

.sidebar-search-icon {
  position: absolute;
  left: 16px;
  color: var(--color-text-muted);
}

.sidebar-search-input {
  width: 100%;
  height: 28px;
  padding: 0 8px 0 26px;
  background: var(--bg-control);
  border: 1px solid var(--border-control);
  border-radius: var(--radius-control);
  color: var(--color-text);
  font-size: 12px;
  outline: none;
}

.sidebar-search-input:focus {
  border-color: var(--accent);
}

.sidebar-file-list {
  flex: 1;
  overflow-y: auto;
  padding: 6px;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.sidebar-file-item {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  padding: 7px 8px;
  border: 1px solid transparent;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-text-secondary);
  text-align: left;
  cursor: pointer;
  transition: var(--transition-fast);
}

.sidebar-file-item:hover {
  background: var(--bg-control-hover);
  color: var(--color-text);
}

.sidebar-file-item.active {
  background: var(--accent-subtle);
  border-color: rgba(0, 120, 212, 0.35);
  color: var(--color-text);
}

.sidebar-file-item.non-text {
  opacity: 0.6;
}

.file-item-icon {
  color: var(--color-text-muted);
  flex-shrink: 0;
}

.sidebar-file-item.active .file-item-icon {
  color: var(--accent-light);
}

.file-item-info {
  min-width: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
}

.file-item-name {
  font-size: 12px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.file-item-meta {
  font-size: 10.5px;
  color: var(--color-text-muted);
}

/* ---- Main Code Pane ---- */
.viewer-main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  background-color: var(--bg-app-alt);
  overflow: hidden;
}

.code-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 8px 12px;
  background-color: #222222;
  border-bottom: 1px solid var(--border-color);
  flex-shrink: 0;
}

.code-search-box {
  display: flex;
  align-items: center;
  gap: 4px;
  width: clamp(240px, 28vw, 440px);
  height: 28px;
  padding: 0 6px 0 8px;
  background: var(--bg-control);
  border: 1px solid var(--border-control);
  border-radius: var(--radius-control);
}

.code-search-box:focus-within {
  border-color: var(--accent);
}

.code-search-icon {
  color: var(--color-text-muted);
  flex-shrink: 0;
}

.code-search-input {
  flex: 1;
  min-width: 0;
  height: 100%;
  border: none;
  background: transparent;
  color: var(--color-text);
  font-size: 12px;
  outline: none;
}

.match-counter {
  font-size: 11px;
  color: var(--color-text-muted);
  padding: 0 4px;
}

.match-nav-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  border: none;
  border-radius: var(--radius-xs);
  background: transparent;
  color: var(--color-text-secondary);
  cursor: pointer;
}

.match-nav-btn:hover {
  background: var(--bg-control-hover);
  color: var(--color-text);
}

.truncated-pill {
  font-size: 11.5px;
  color: var(--level-warning);
  background: var(--status-warning-fill);
  border: 1px solid var(--status-warning-stroke);
  padding: 2px 8px;
  border-radius: var(--radius-pill);
}

.viewer-state {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  color: var(--color-text-muted);
  padding: 24px;
  text-align: center;
}

.viewer-state.error {
  color: var(--level-error);
}

.state-title {
  font-size: 13.5px;
  font-weight: 500;
  color: var(--color-text);
}

.state-sub {
  font-size: 12px;
  color: var(--color-text-muted);
}

.code-scroll {
  flex: 1;
  overflow: auto;
  padding: 8px 0;
  user-select: text;
  -webkit-user-select: text;
}

.code-table {
  display: table;
  width: 100%;
  font-size: 12.5px;
  line-height: 20px;
}

.code-line {
  display: table-row;
}

.code-line:hover {
  background-color: rgba(255, 255, 255, 0.03);
}

.code-line.is-active-match {
  background-color: rgba(0, 120, 212, 0.18);
}

.line-num {
  display: table-cell;
  width: 1%;
  min-width: 44px;
  padding: 0 12px 0 10px;
  text-align: right;
  color: rgba(255, 255, 255, 0.3);
  border-right: 1px solid rgba(255, 255, 255, 0.06);
  user-select: none;
  -webkit-user-select: none;
  vertical-align: top;
}

.line-text {
  display: table-cell;
  padding: 0 16px 0 14px;
  color: rgba(255, 255, 255, 0.9);
  white-space: pre;
}

.word-wrap .line-text {
  white-space: pre-wrap;
  word-break: break-all;
}

/* ---- Syntax Highlighting Tokens (VS Code / Fluent Dark) ---- */
:deep(.hl-key) {
  color: #9cdcfe;
}

:deep(.hl-string) {
  color: #ce9178;
}

:deep(.hl-number) {
  color: #b5cea8;
}

:deep(.hl-bool) {
  color: #569cd6;
}

:deep(.hl-comment) {
  color: #6a9955;
  font-style: italic;
}

:deep(.hl-section) {
  color: #dcdcaa;
  font-weight: 600;
}

:deep(.hl-value) {
  color: #d4d4d4;
}

:deep(.hl-match) {
  background-color: rgba(252, 225, 0, 0.35);
  color: #ffffff;
  border-radius: 2px;
  padding: 0 1px;
}
</style>
