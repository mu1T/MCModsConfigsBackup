<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import type {
  AppSettings,
  BackupProgress,
  CrossVersionExecuteResult,
  ModInfo,
  PackItem,
  PrepareRestoreResult,
} from '../types'
import SvgIcon from '../components/SvgIcon.vue'
import ConfirmModal from '../components/ConfirmModal.vue'
import ProgressOverlay from '../components/ProgressOverlay.vue'
import RestoreReviewModal from '../components/RestoreReviewModal.vue'
import ContextMenu from '../components/ContextMenu.vue'
import ConfigViewerModal from '../components/ConfigViewerModal.vue'
import CrossVersionMigrateModal from '../components/CrossVersionMigrateModal.vue'
import { useToast } from '../composables/useToast'
import { useConfirm } from '../composables/useConfirm'
import { renderMcText, stripMcCodes } from '../utils/mcText'
import {
  cancelBackup,
  commitRestore,
  executeBackup,
  locateModFile,
  openModConfig,
  openPathInExplorer,
  prepareRestore,
  scanModsAndConfigs,
  scanVersionAssets,
  scanVersions,
  selectFolder,
  subscribeToBackupProgress,
} from '../utils/wails'

const props = defineProps<{
  settings: AppSettings
}>()

const emit = defineEmits<{
  (e: 'update-settings', cfg: AppSettings): void
  (e: 'open-settings'): void
  (e: 'version-change', version: string): void
  (e: 'mods-count-change', count: number): void
}>()

const { errorMsg, successMsg, showMessage } = useToast()
const { confirmState, showConfirm, onConfirmModalConfirm, onConfirmModalCancel } = useConfirm()

const versions = ref<string[]>([])
const selectedVersion = ref('')
const versionsLoading = ref(false)
const allMods = ref<ModInfo[]>([])
const resourcePacks = ref<PackItem[]>([])
const shaderPacks = ref<PackItem[]>([])
const schematics = ref<PackItem[]>([])
const hasResourcePackOrder = ref(false)
const hasScanned = ref(false)
const versionChangedNotice = ref(false)

const searchQuery = ref('')
const filterTab = ref<'all' | 'config' | 'selected' | 'resourcepacks' | 'shaderpacks' | 'schematics'>('all')

// Progress overlay state
const overlayVisible = ref(false)
const overlayTitle = ref('正在处理')
const overlayText = ref('')
const overlayShowProgress = ref(false)
const overlayCancellable = ref(false)
const backupProgress = ref<BackupProgress>({ current: 0, total: 0, filename: '' })

// Restore review modal state
const restoreModalVisible = ref(false)
const restoreReviewData = ref<PrepareRestoreResult | null>(null)

// Context menu state
const ctxMenu = ref<{ visible: boolean; x: number; y: number; mod: ModInfo | null }>({
  visible: false,
  x: 0,
  y: 0,
  mod: null,
})

// Built-in text config viewer state
const viewerState = ref<{
  visible: boolean
  mod: ModInfo | null
  initialRelPath: string
  directFile: { title: string; fullPath: string; relPath: string } | null
}>({
  visible: false,
  mod: null,
  initialRelPath: '',
  directFile: null,
})

const migrateModalVisible = ref(false)

const handleMigrateCompleted = async (res: CrossVersionExecuteResult) => {
  showMessage(res.message)
  if (selectedVersion.value) {
    await handleScanMods()
  }
}

const openConfigViewer = (mod: ModInfo, relPath = '') => {
  viewerState.value = {
    visible: true,
    mod,
    initialRelPath: relPath,
    directFile: null,
  }
}

const openDirectTextViewer = (title: string, fullPath: string, relPath: string) => {
  viewerState.value = {
    visible: true,
    mod: null,
    initialRelPath: '',
    directFile: { title, fullPath, relPath },
  }
}

let unsubscribeProgress: (() => void) | null = null

// Computed counts & filtering
const withConfigCount = computed(() => allMods.value.filter((m) => m.configs && m.configs.length > 0).length)
const selectedCount = computed(() => allMods.value.filter((m) => m.selected).length)
const selectedRPCount = computed(() => resourcePacks.value.filter((p) => p.selected).length)
const selectedSPCount = computed(() => shaderPacks.value.filter((p) => p.selected).length)
const selectedSchemCount = computed(() => schematics.value.filter((p) => p.selected).length)
const isModTab = computed(() => filterTab.value === 'all' || filterTab.value === 'config' || filterTab.value === 'selected')

const filteredMods = computed(() => {
  const kw = searchQuery.value.trim().toLowerCase()
  return allMods.value.filter((m) => {
    if (filterTab.value === 'config' && (!m.configs || m.configs.length === 0)) return false
    if (filterTab.value === 'selected' && !m.selected) return false
    if (!kw) return true
    if (m.id.toLowerCase().includes(kw) || m.name.toLowerCase().includes(kw)) return true
    if (m.configs && m.configs.some((c) => c.toLowerCase().includes(kw))) return true
    return false
  })
})

const filteredPacks = computed(() => {
  const kw = searchQuery.value.trim().toLowerCase()
  const list =
    filterTab.value === 'resourcepacks'
      ? resourcePacks.value
      : filterTab.value === 'shaderpacks'
        ? shaderPacks.value
        : schematics.value
  if (!kw) return list
  return list.filter(
    (p) =>
      p.name.toLowerCase().includes(kw) ||
      stripMcCodes(p.display_name || '').toLowerCase().includes(kw) ||
      stripMcCodes(p.description || '').toLowerCase().includes(kw)
  )
})

const formatBytes = (bytes: number) => {
  if (!bytes || bytes <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB']
  const i = Math.min(units.length - 1, Math.floor(Math.log(bytes) / Math.log(1024)))
  const val = bytes / Math.pow(1024, i)
  return `${val >= 100 || i === 0 ? Math.round(val) : val.toFixed(1)} ${units[i]}`
}

const refreshVersions = async () => {
  const mcDir = props.settings.mc_dir
  if (!mcDir) {
    versions.value = []
    selectedVersion.value = ''
    return
  }
  versionsLoading.value = true
  try {
    const dirs = await scanVersions(mcDir)
    versions.value = dirs
    if (dirs.length === 0) {
      selectedVersion.value = ''
    } else if (!dirs.includes(selectedVersion.value)) {
      selectedVersion.value = dirs[0]
    }
  } catch (e: any) {
    showMessage(`扫描版本失败: ${e?.message || e}`, true)
  } finally {
    versionsLoading.value = false
  }
}

watch(
  () => props.settings.mc_dir,
  () => {
    void refreshVersions()
  },
  { immediate: true }
)

watch(selectedVersion, (ver, oldVer) => {
  emit('version-change', ver)
  if (oldVer && ver !== oldVer && (allMods.value.length > 0 || hasScanned.value)) {
    allMods.value = []
    resourcePacks.value = []
    shaderPacks.value = []
    schematics.value = []
    hasResourcePackOrder.value = false
    hasScanned.value = false
    versionChangedNotice.value = true
    emit('mods-count-change', 0)
  }
})

const handleQuickBrowse = async (field: 'mc_dir' | 'backup_dir') => {
  const title = field === 'mc_dir' ? '选择 .minecraft 目录' : '选择备份输出文件夹'
  const picked = await selectFolder(title)
  if (picked) {
    emit('update-settings', { ...props.settings, [field]: picked })
  }
}

const handleOpenDir = async (dirPath: string) => {
  if (!dirPath) return
  try {
    await openPathInExplorer(dirPath)
  } catch (e: any) {
    showMessage(`无法打开目录: ${e?.message || e}`, true)
  }
}

const toggleOption = (
  field: 'backup_cache' | 'backup_resourcepacks' | 'backup_shaderpacks' | 'backup_schematics' | 'cpu_ultra',
  val: boolean
) => {
  emit('update-settings', { ...props.settings, [field]: val })
  if (field === 'backup_resourcepacks') {
    resourcePacks.value.forEach((p) => (p.selected = val))
  } else if (field === 'backup_shaderpacks') {
    shaderPacks.value.forEach((p) => (p.selected = val))
  } else if (field === 'backup_schematics') {
    schematics.value.forEach((p) => (p.selected = val))
  }
}

const handleScanMods = async () => {
  if (!props.settings.mc_dir || !selectedVersion.value) {
    showMessage('请先设置 Minecraft 目录并选择一个游戏版本', true)
    return
  }
  overlayTitle.value = '正在扫描模组与资源'
  overlayText.value = `正在分析版本 [${selectedVersion.value}] 的模组、材质包、光影包与投影...`
  overlayShowProgress.value = false
  overlayCancellable.value = false
  overlayVisible.value = true

  try {
    const [res, assets] = await Promise.all([
      scanModsAndConfigs(props.settings.mc_dir, selectedVersion.value),
      scanVersionAssets(props.settings.mc_dir, selectedVersion.value),
    ])
    allMods.value = (res.mods || []).map((m) => ({
      ...m,
      selected: m.configs && m.configs.length > 0,
    }))
    resourcePacks.value = (assets.resource_packs?.items || []).map((p) => ({
      ...p,
      selected: props.settings.backup_resourcepacks,
    }))
    shaderPacks.value = (assets.shader_packs?.items || []).map((p) => ({
      ...p,
      selected: props.settings.backup_shaderpacks,
    }))
    schematics.value = (assets.schematics?.items || []).map((p) => ({
      ...p,
      selected: props.settings.backup_schematics,
    }))
    hasResourcePackOrder.value = Boolean(assets.has_resourcepack_order)
    hasScanned.value = true
    versionChangedNotice.value = false
    emit('mods-count-change', allMods.value.length)
    showMessage(
      `扫描完成：${allMods.value.length} 模组，${resourcePacks.value.length} 材质包，${shaderPacks.value.length} 光影/配置，${schematics.value.length} 投影`
    )
  } catch (e: any) {
    showMessage(`扫描失败: ${e?.message || e}`, true)
  } finally {
    overlayVisible.value = false
  }
}

const selectVisibleAll = () => {
  if (isModTab.value) {
    for (const m of filteredMods.value) m.selected = true
  } else {
    for (const p of filteredPacks.value) p.selected = true
  }
}

const selectOnlyWithConfig = () => {
  for (const m of allMods.value) {
    m.selected = Boolean(m.configs && m.configs.length > 0)
  }
}

const clearAllSelection = () => {
  if (isModTab.value) {
    for (const m of allMods.value) m.selected = false
  } else {
    for (const p of filteredPacks.value) p.selected = false
  }
}

const openContextMenu = (e: MouseEvent, mod: ModInfo) => {
  ctxMenu.value = {
    visible: true,
    x: e.clientX,
    y: e.clientY,
    mod,
  }
}

const handleLocateJar = async (mod: ModInfo) => {
  try {
    await locateModFile(mod.jar_path)
  } catch (e: any) {
    showMessage(`定位文件失败: ${e?.message || e}`, true)
  }
}

const handleOpenConfig = async (mod: ModInfo, relPath: string) => {
  try {
    await openModConfig(mod.config_dir, relPath)
  } catch (e: any) {
    showMessage(`打开配置失败: ${e?.message || e}`, true)
  }
}

const handleBackup = async () => {
  if (!props.settings.mc_dir || !selectedVersion.value) {
    showMessage('请先设置目录并选择版本', true)
    return
  }
  if (!props.settings.backup_dir) {
    showMessage('请先设置备份输出文件夹', true)
    return
  }
  const selectedIDs = allMods.value.filter((m) => m.selected).map((m) => m.id)
  const selectedRPs = resourcePacks.value.filter((p) => p.selected).map((p) => p.name)
  const selectedSPs = shaderPacks.value.filter((p) => p.selected).map((p) => p.name)
  const selectedSchems = schematics.value.filter((p) => p.selected).map((p) => p.name)

  const useRP = selectedRPs.length > 0 || (!hasScanned.value && props.settings.backup_resourcepacks)
  const useSP = selectedSPs.length > 0 || (!hasScanned.value && props.settings.backup_shaderpacks)
  const useSchem = selectedSchems.length > 0 || (!hasScanned.value && props.settings.backup_schematics)

  if (selectedIDs.length === 0 && !props.settings.backup_cache && !useRP && !useSP && !useSchem) {
    showMessage('未选中任何需要备份的模组、地图缓存、材质包、光影包或投影文件', true)
    return
  }

  backupProgress.value = { current: 0, total: 0, filename: '正在统计待打包文件...' }
  overlayTitle.value = '正在打包备份'
  overlayText.value = '正在分析待打包的配置、缓存与资源包文件...'
  overlayShowProgress.value = true
  overlayCancellable.value = true
  overlayVisible.value = true

  try {
    const res = await executeBackup(
      props.settings.mc_dir,
      selectedVersion.value,
      selectedIDs,
      props.settings.backup_dir,
      {
        backup_cache: props.settings.backup_cache,
        backup_resourcepacks: useRP,
        backup_shaderpacks: useSP,
        backup_schematics: useSchem,
        selected_resourcepacks: selectedRPs,
        selected_shaderpacks: selectedSPs,
        selected_schematics: selectedSchems,
        cpu_ultra: props.settings.cpu_ultra,
      }
    )
    showMessage(res.message)
  } catch (e: any) {
    const msg = String(e?.message || e)
    if (msg.includes('USER_CANCELLED')) {
      showMessage('已取消备份任务，未完成的压缩包已自动清理')
    } else {
      showMessage(`备份失败: ${msg}`, true)
    }
  } finally {
    overlayVisible.value = false
  }
}

const handleCancelBackupClick = () => {
  showConfirm({
    title: '取消备份任务',
    message: '是否取消当前备份？',
    detail: '取消后将自动删除尚未完成的压缩包。',
    icon: 'warning',
    confirmText: '确认取消',
    cancelText: '继续备份',
    isDanger: true,
    onConfirm: () => {
      void cancelBackup()
    },
  })
}

const handlePrepareRestore = async () => {
  if (!props.settings.mc_dir || !selectedVersion.value) {
    showMessage('请先确认 Minecraft 目录与版本设置', true)
    return
  }
  try {
    const res = await prepareRestore(props.settings.mc_dir, selectedVersion.value)
    if (!res) {
      return // user cancelled file dialog
    }
    restoreReviewData.value = res
    restoreModalVisible.value = true
  } catch (e: any) {
    showMessage(`分析备份文件失败: ${e?.message || e}`, true)
  }
}

const handleConfirmRestore = async (approvedFiles: string[]) => {
  const data = restoreReviewData.value
  restoreModalVisible.value = false
  if (!data || approvedFiles.length === 0) {
    showMessage('没有可还原的配置文件', true)
    return
  }

  overlayTitle.value = '正在还原配置'
  overlayText.value = `正在覆盖写入 ${approvedFiles.length} 项配置到版本 [${selectedVersion.value}]...`
  overlayShowProgress.value = false
  overlayCancellable.value = false
  overlayVisible.value = true

  try {
    const res = await commitRestore(props.settings.mc_dir, selectedVersion.value, data.zip_path, approvedFiles)
    overlayVisible.value = false
    showMessage(res.message)
    await handleScanMods()
  } catch (e: any) {
    overlayVisible.value = false
    showMessage(`还原失败: ${e?.message || e}`, true)
  }
}

const formatConfigTag = (cfg: string) => {
  return cfg.replace(/^(\.\.\/)+/, '')
}

onMounted(() => {
  unsubscribeProgress = subscribeToBackupProgress((p) => {
    if (!p) return
    backupProgress.value = p
    overlayText.value = p.filename ? `正在归档: ${p.filename}` : '正在归档...'
  })
})

onUnmounted(() => {
  unsubscribeProgress?.()
})
</script>

<template>
  <div class="workbench-view">
    <!-- Floating Toast Notifications (WinUI 3 style) -->
    <transition-group name="toast-slide" tag="div" class="toast-floating-container">
      <div v-if="successMsg" key="success-toast" class="toast-item success-toast">
        <div class="toast-icon-wrap">
          <SvgIcon name="check" :size="15" />
        </div>
        <div class="toast-body">
          <span class="toast-title">操作完成</span>
          <span class="toast-msg">{{ successMsg }}</span>
        </div>
        <button class="toast-close-btn" title="关闭通知" @click="successMsg = ''">
          <SvgIcon name="close" :size="12" />
        </button>
      </div>

      <div v-if="errorMsg" key="error-toast" class="toast-item error-toast">
        <div class="toast-icon-wrap">
          <SvgIcon name="alert-triangle" :size="15" />
        </div>
        <div class="toast-body">
          <span class="toast-title">提示与警告</span>
          <span class="toast-msg">{{ errorMsg }}</span>
        </div>
        <button class="toast-close-btn" title="关闭通知" @click="errorMsg = ''">
          <SvgIcon name="close" :size="12" />
        </button>
      </div>
    </transition-group>

    <!-- Master-Detail Split Workbench -->
    <div class="workbench-layout">
      <!-- Left Master Panel -->
      <aside class="workbench-master">
        <!-- Section 1: Environment Paths -->
        <section class="master-section">
          <div class="section-head-row">
            <span class="section-heading">目录环境</span>
          </div>

          <div class="env-path-list">
            <div class="env-path-item">
              <button
                class="env-line"
                :title="settings.mc_dir ? `点击打开: ${settings.mc_dir}` : '未配置 .minecraft 目录'"
                @click="handleOpenDir(settings.mc_dir)"
              >
                <SvgIcon name="folder" :size="13" class="env-icon" />
                <div class="env-text-col">
                  <span class="env-label">Minecraft 目录</span>
                  <span class="env-value mono-font">{{ settings.mc_dir || '未配置目录' }}</span>
                </div>
              </button>
              <button class="btn-icon-sm" title="选择 .minecraft 目录" @click="handleQuickBrowse('mc_dir')">
                <SvgIcon name="external-link" :size="12" />
              </button>
            </div>

            <div class="env-path-item">
              <button
                class="env-line"
                :title="settings.backup_dir ? `点击打开: ${settings.backup_dir}` : '未配置备份输出目录'"
                @click="handleOpenDir(settings.backup_dir)"
              >
                <SvgIcon name="archive" :size="13" class="env-icon" />
                <div class="env-text-col">
                  <span class="env-label">备份输出目录</span>
                  <span class="env-value mono-font">{{ settings.backup_dir || '未配置目录' }}</span>
                </div>
              </button>
              <button class="btn-icon-sm" title="选择备份输出文件夹" @click="handleQuickBrowse('backup_dir')">
                <SvgIcon name="external-link" :size="12" />
              </button>
            </div>
          </div>
        </section>

        <!-- Section 2: Version Selector -->
        <section class="master-section">
          <div class="section-head-row">
            <span class="section-heading">游戏版本</span>
            <button
              class="inline-action-btn"
              :disabled="versionsLoading"
              title="重新扫描 versions 目录"
              @click="refreshVersions"
            >
              <SvgIcon name="refresh" :size="12" :class="{ spinning: versionsLoading }" />
              <span>刷新</span>
            </button>
          </div>

          <select
            v-model="selectedVersion"
            class="select-control version-select mono-font"
            :disabled="versions.length === 0"
          >
            <option v-if="versions.length === 0" value="">
              {{ settings.mc_dir ? '未在 versions 下找到版本' : '请先选择 .minecraft 目录' }}
            </option>
            <option v-for="v in versions" :key="v" :value="v">{{ v }}</option>
          </select>

          <button
            class="btn btn-primary btn-full"
            :disabled="!settings.mc_dir || !selectedVersion"
            @click="handleScanMods"
          >
            <SvgIcon name="search" :size="15" />
            <span>扫描模组及配置</span>
          </button>
        </section>

        <!-- Section 3: Backup & Restore Actions -->
        <section class="master-section">
          <div class="section-head-row">
            <span class="section-heading">备份与还原</span>
            <span v-if="hasScanned" class="count-hint mono-font">已选 {{ selectedCount }} 项</span>
          </div>

          <div class="action-stack">
            <button
              class="btn btn-success btn-full"
              :disabled="
                !settings.mc_dir ||
                !selectedVersion ||
                (selectedCount === 0 &&
                  selectedRPCount === 0 &&
                  selectedSPCount === 0 &&
                  selectedSchemCount === 0 &&
                  !settings.backup_cache &&
                  !settings.backup_resourcepacks &&
                  !settings.backup_shaderpacks &&
                  !settings.backup_schematics)
              "
              @click="handleBackup"
            >
              <SvgIcon name="backup" :size="15" />
              <span>备份选中内容{{ selectedCount > 0 ? ` (${selectedCount} 模组)` : '' }}</span>
            </button>

            <button
              class="btn btn-secondary btn-full"
              :disabled="!settings.mc_dir || !selectedVersion"
              @click="handlePrepareRestore"
            >
              <SvgIcon name="restore" :size="15" />
              <span>还原指定备份 (ZIP)</span>
            </button>

            <button
              class="btn btn-migrate btn-full"
              :disabled="!settings.mc_dir || versions.length < 2"
              title="将旧版本共同模组的配置、按键、资源包与光影包直接迁移至新版本"
              @click="migrateModalVisible = true"
            >
              <SvgIcon name="layers" :size="15" />
              <span>跨版本迁移</span>
            </button>
          </div>
        </section>

        <!-- Section 4: Quick Options -->
        <section class="master-section master-section-footer">
          <span class="section-heading">备份包含项</span>
          <label class="quick-toggle" title="包含 Voxy、Xaero、Distant Horizons 地图缓存及 Litematica 投影目录">
            <input
              type="checkbox"
              class="winui-checkbox"
              :checked="settings.backup_cache"
              @change="toggleOption('backup_cache', ($event.target as HTMLInputElement).checked)"
            />
            <span>地图缓存 (Voxy / Xaero / DH)</span>
          </label>
          <label class="quick-toggle" title="备份当前版本的 resourcepacks 材质包">
            <input
              type="checkbox"
              class="winui-checkbox"
              :checked="settings.backup_resourcepacks"
              @change="toggleOption('backup_resourcepacks', ($event.target as HTMLInputElement).checked)"
            />
            <span>材质包 (resourcepacks)</span>
          </label>
          <label class="quick-toggle" title="备份当前版本的 shaderpacks 光影包及 .txt 光影配置文件">
            <input
              type="checkbox"
              class="winui-checkbox"
              :checked="settings.backup_shaderpacks"
              @change="toggleOption('backup_shaderpacks', ($event.target as HTMLInputElement).checked)"
            />
            <span>光影包及配置 (shaderpacks)</span>
          </label>
          <label class="quick-toggle" title="备份当前版本的 schematics 投影文件 (.litematic / .schem)">
            <input
              type="checkbox"
              class="winui-checkbox"
              :checked="settings.backup_schematics"
              @change="toggleOption('backup_schematics', ($event.target as HTMLInputElement).checked)"
            />
            <span>投影文件 (schematics)</span>
          </label>
        </section>
      </aside>

      <!-- Right Detail Panel -->
      <section class="workbench-detail">
        <!-- Toolbar -->
        <div class="detail-toolbar">
          <div class="search-input-box">
            <SvgIcon name="search" :size="14" class="search-box-icon" />
            <input
              v-model="searchQuery"
              type="text"
              class="search-text-input"
              placeholder="输入模组 ID、名称或配置文件名进行检索..."
            />
            <button v-if="searchQuery" class="btn-clear-search" title="清空搜索" @click="searchQuery = ''">
              <SvgIcon name="close" :size="11" />
            </button>
          </div>

          <div class="filter-segments" role="tablist" aria-label="内容筛选">
            <button
              class="filter-seg"
              :class="{ active: filterTab === 'all' }"
              @click="filterTab = 'all'"
            >
              全部 <span class="seg-count">{{ allMods.length }}</span>
            </button>
            <button
              class="filter-seg"
              :class="{ active: filterTab === 'config' }"
              @click="filterTab = 'config'"
            >
              有配置 <span class="seg-count">{{ withConfigCount }}</span>
            </button>
            <button
              class="filter-seg"
              :class="{ active: filterTab === 'selected' }"
              @click="filterTab = 'selected'"
            >
              已选模组 <span class="seg-count">{{ selectedCount }}</span>
            </button>
            <span class="seg-divider" aria-hidden="true" />
            <button
              class="filter-seg"
              :class="{ active: filterTab === 'resourcepacks' }"
              title="自定义选择要备份的材质包（自动记忆 MC 加载顺序）"
              @click="filterTab = 'resourcepacks'"
            >
              材质包 <span class="seg-count">{{ selectedRPCount }}/{{ resourcePacks.length }}</span>
            </button>
            <button
              class="filter-seg"
              :class="{ active: filterTab === 'shaderpacks' }"
              title="自定义选择要备份的光影包并查看光影 .txt 配置文件"
              @click="filterTab = 'shaderpacks'"
            >
              光影包 <span class="seg-count">{{ selectedSPCount }}/{{ shaderPacks.length }}</span>
            </button>
            <button
              class="filter-seg"
              :class="{ active: filterTab === 'schematics' }"
              title="自定义选择要备份的 Litematica 投影文件"
              @click="filterTab = 'schematics'"
            >
              投影 <span class="seg-count">{{ selectedSchemCount }}/{{ schematics.length }}</span>
            </button>
          </div>
        </div>

        <!-- Bulk Selection Sub-bar -->
        <div v-if="hasScanned" class="selection-bar">
          <span v-if="isModTab" class="selection-summary">
            当前显示 <strong class="mono-font">{{ filteredMods.length }}</strong> 个模组 · 右键列表项可快速定位 JAR 与配置文件
          </span>
          <span v-else-if="filterTab === 'resourcepacks'" class="selection-summary">
            共 <strong class="mono-font">{{ filteredPacks.length }}</strong> 个材质包
            <span v-if="hasResourcePackOrder" class="order-hint"> · 备份时自动记忆 options.txt 材质包加载顺序</span>
          </span>
          <span v-else-if="filterTab === 'shaderpacks'" class="selection-summary">
            共 <strong class="mono-font">{{ filteredPacks.length }}</strong> 项光影/配置 · 点击配置标签或眼睛图标可直接查看光影参数
          </span>
          <span v-else class="selection-summary">
            共 <strong class="mono-font">{{ filteredPacks.length }}</strong> 项投影文件/目录
          </span>
          <div class="selection-actions">
            <button class="text-btn" @click="selectVisibleAll">全选当前</button>
            <button v-if="isModTab" class="text-btn" @click="selectOnlyWithConfig">仅选有配置</button>
            <button class="text-btn" @click="clearAllSelection">清空勾选</button>
          </div>
        </div>

        <!-- List Container -->
        <div class="mod-list-scroll">
          <div v-if="!hasScanned" class="empty-state">
            <div class="empty-icon-wrap">
              <SvgIcon name="package" :size="28" />
            </div>
            <p class="empty-title">
              {{ versionChangedNotice ? '版本已更改，请重新扫描' : '尚未扫描模组与资源列表' }}
            </p>
            <p class="empty-desc">
              在左侧确认 .minecraft 目录与目标版本后，点击「扫描模组及配置」即可查看模组、材质包、光影包与投影文件
            </p>
          </div>

          <!-- Mods View -->
          <template v-else-if="isModTab">
            <div v-if="filteredMods.length === 0" class="empty-state">
              <div class="empty-icon-wrap">
                <SvgIcon name="search" :size="24" />
              </div>
              <p class="empty-title">未找到匹配的模组</p>
              <p class="empty-desc">尝试调整搜索关键字或切换上方筛选标签</p>
            </div>

            <div v-else class="mod-list">
              <div
                v-for="mod in filteredMods"
                :key="`${mod.id}-${mod.jar_name}`"
                class="mod-row"
                :class="{ 'is-selected': mod.selected, 'has-config': mod.configs && mod.configs.length > 0 }"
                @contextmenu.prevent="openContextMenu($event, mod)"
              >
                <label class="mod-chk-wrap" @click.stop>
                  <input v-model="mod.selected" type="checkbox" class="winui-checkbox" />
                </label>

                <div class="mod-icon-box">
                  <img v-if="mod.icon" :src="`data:image/png;base64,${mod.icon}`" :alt="mod.name" />
                  <span v-else class="fallback-icon">{{ (mod.name || mod.id || '?').charAt(0).toUpperCase() }}</span>
                </div>

                <div class="mod-info">
                  <div class="mod-title-line">
                    <span class="mod-name">{{ mod.name }}</span>
                    <span class="mod-ver mono-font">{{ mod.version || '未知版本' }}</span>
                    <span class="mod-id mono-font">{{ mod.id }}</span>
                  </div>
                  <div class="mod-configs-line">
                    <template v-if="mod.configs && mod.configs.length > 0">
                      <button
                        v-for="cfg in mod.configs.slice(0, 4)"
                        :key="cfg"
                        class="cfg-chip mono-font"
                        :title="`点击在内置查看器中预览: ${cfg}`"
                        @click.stop="openConfigViewer(mod, cfg)"
                      >
                        {{ formatConfigTag(cfg) }}
                      </button>
                      <span v-if="mod.configs.length > 4" class="cfg-more mono-font">
                        +{{ mod.configs.length - 4 }} 项
                      </span>
                    </template>
                    <span v-else class="no-config-text">未匹配到配置文件</span>
                  </div>
                </div>

                <div class="mod-right-col">
                  <span v-if="mod.configs && mod.configs.length > 0" class="matched-badge">
                    已匹配 {{ mod.configs.length }} 项
                  </span>
                  <button
                    v-if="mod.configs && mod.configs.length > 0"
                    class="row-action-btn"
                    title="在内置文本查看器中预览配置"
                    @click.stop="openConfigViewer(mod, mod.configs[0])"
                  >
                    <SvgIcon name="eye" :size="14" />
                  </button>
                  <button
                    class="row-action-btn"
                    title="在资源管理器中定位 JAR 文件"
                    @click.stop="handleLocateJar(mod)"
                  >
                    <SvgIcon name="folder" :size="14" />
                  </button>
                </div>
              </div>
            </div>
          </template>

          <!-- Resource Packs / Shader Packs / Schematics View -->
          <template v-else>
            <div v-if="filteredPacks.length === 0" class="empty-state">
              <div class="empty-icon-wrap">
                <SvgIcon name="archive" :size="24" />
              </div>
              <p class="empty-title">
                {{
                  filterTab === 'resourcepacks'
                    ? '未找到材质包'
                    : filterTab === 'shaderpacks'
                      ? '未找到光影包或光影配置文件'
                      : '未找到投影文件'
                }}
              </p>
              <p class="empty-desc">请确认当前版本目录或全局 .minecraft 目录下是否存在对应文件</p>
            </div>

            <div v-else class="mod-list">
              <div
                v-for="pack in filteredPacks"
                :key="pack.name"
                class="mod-row pack-row"
                :class="{ 'is-selected': pack.selected }"
              >
                <label class="mod-chk-wrap" @click.stop>
                  <input v-model="pack.selected" type="checkbox" class="winui-checkbox" />
                </label>

                <div class="pack-icon-box" :class="{ 'is-shader': filterTab === 'shaderpacks' && !pack.is_config }">
                  <img
                    v-if="pack.icon"
                    :src="`data:image/png;base64,${pack.icon}`"
                    :alt="stripMcCodes(pack.display_name || pack.name)"
                    class="pixel-art-icon"
                  />
                  <SvgIcon
                    v-else
                    :name="
                      pack.is_config
                        ? 'file-text'
                        : filterTab === 'shaderpacks'
                          ? 'zap'
                          : pack.is_dir
                            ? 'folder'
                            : 'archive'
                    "
                    :size="18"
                  />
                </div>

                <div class="mod-info">
                  <div class="mod-title-line">
                    <span
                      class="mod-name mc-styled-text"
                      v-html="renderMcText(pack.display_name || pack.name)"
                    />
                    <span v-if="pack.mc_version" class="mc-ver-badge mono-font">MC {{ pack.mc_version }}</span>
                    <span v-if="pack.is_config" class="matched-badge">光影配置</span>
                    <span v-else-if="pack.is_dir" class="mod-ver">文件夹</span>
                    <span class="mod-ver mono-font">{{ formatBytes(pack.size) }}</span>
                  </div>

                  <div
                    v-if="pack.description"
                    class="pack-desc mc-styled-text"
                    v-html="renderMcText(pack.description)"
                  />

                  <div
                    v-if="pack.companion_config_path || (pack.features && pack.features.length > 0)"
                    class="mod-configs-line"
                  >
                    <button
                      v-if="pack.companion_config_path"
                      class="cfg-chip mono-font"
                      :title="`点击在内置查看器中查看光影配置: ${pack.companion_config_name}`"
                      @click.stop="
                        openDirectTextViewer(
                          stripMcCodes(pack.display_name || pack.name),
                          pack.companion_config_path!,
                          `shaderpacks/${pack.companion_config_name}`
                        )
                      "
                    >
                      查看配置: {{ pack.companion_config_name }}
                    </button>
                    <span v-for="feat in pack.features || []" :key="feat" class="shader-feat-pill">
                      {{ feat }}
                    </span>
                  </div>
                </div>

                <div class="mod-right-col">
                  <button
                    v-if="pack.is_config && pack.full_path"
                    class="row-action-btn"
                    title="在内置文本查看器中查看光影配置文件"
                    @click.stop="openDirectTextViewer(pack.name, pack.full_path, pack.archive_rel || pack.name)"
                  >
                    <SvgIcon name="eye" :size="14" />
                  </button>
                  <button
                    v-else-if="pack.companion_config_path"
                    class="row-action-btn"
                    title="查看配套光影配置文件"
                    @click.stop="
                      openDirectTextViewer(
                        pack.name,
                        pack.companion_config_path,
                        `shaderpacks/${pack.companion_config_name}`
                      )
                    "
                  >
                    <SvgIcon name="eye" :size="14" />
                  </button>
                  <button
                    v-if="pack.full_path"
                    class="row-action-btn"
                    title="在资源管理器中定位"
                    @click.stop="locateModFile(pack.full_path)"
                  >
                    <SvgIcon name="folder" :size="14" />
                  </button>
                </div>
              </div>
            </div>
          </template>
        </div>
      </section>
    </div>

    <!-- Modals & Overlays -->
    <ContextMenu
      :visible="ctxMenu.visible"
      :x="ctxMenu.x"
      :y="ctxMenu.y"
      :mod="ctxMenu.mod"
      @close="ctxMenu.visible = false"
      @locate-jar="handleLocateJar"
      @view-config="openConfigViewer"
      @open-config="handleOpenConfig"
    />

    <ConfigViewerModal
      :visible="viewerState.visible"
      :mod="viewerState.mod"
      :initial-rel-path="viewerState.initialRelPath"
      :direct-file="viewerState.directFile"
      @close="viewerState.visible = false"
    />

    <CrossVersionMigrateModal
      :visible="migrateModalVisible"
      :mc-dir="settings.mc_dir"
      :backup-dir="settings.backup_dir"
      :versions="versions"
      :current-version="selectedVersion"
      @close="migrateModalVisible = false"
      @completed="handleMigrateCompleted"
    />

    <ProgressOverlay
      :visible="overlayVisible"
      :title="overlayTitle"
      :text="overlayText"
      :show-progress="overlayShowProgress"
      :current="backupProgress.current"
      :total="backupProgress.total"
      :cancellable="overlayCancellable"
      @cancel="handleCancelBackupClick"
    />

    <RestoreReviewModal
      :visible="restoreModalVisible"
      :data="restoreReviewData"
      @close="restoreModalVisible = false"
      @confirm="handleConfirmRestore"
    />

    <ConfirmModal
      :visible="confirmState.visible"
      :title="confirmState.title"
      :message="confirmState.message"
      :detail="confirmState.detail"
      :icon="confirmState.icon"
      :confirm-text="confirmState.confirmText"
      :cancel-text="confirmState.cancelText"
      :is-danger="confirmState.isDanger"
      :show-cancel="confirmState.showCancel"
      @confirm="onConfirmModalConfirm"
      @cancel="onConfirmModalCancel"
    />
  </div>
</template>

<style scoped>
.workbench-view {
  position: relative;
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  height: 100%;
  width: 100%;
  padding-bottom: 12px;
}

/* ---- Toast Notifications ---- */
.toast-floating-container {
  position: fixed;
  top: 58px;
  right: 18px;
  z-index: 9990;
  display: flex;
  flex-direction: column;
  gap: 8px;
  max-width: 380px;
  pointer-events: none;
}

.toast-item {
  pointer-events: auto;
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 10px 12px;
  border-radius: var(--radius-card);
  background-color: var(--bg-surface-alt);
  border: 1px solid var(--border-color);
  box-shadow: var(--shadow-flyout);
}

.toast-item.success-toast {
  border-color: var(--status-success-stroke);
}

.toast-item.success-toast .toast-icon-wrap {
  color: var(--level-success);
  background-color: var(--status-success-fill);
}

.toast-item.error-toast {
  border-color: var(--status-error-stroke);
}

.toast-item.error-toast .toast-icon-wrap {
  color: var(--level-error);
  background-color: var(--status-error-fill);
}

.toast-icon-wrap {
  width: 26px;
  height: 26px;
  border-radius: 6px;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.toast-body {
  display: flex;
  flex-direction: column;
  gap: 2px;
  flex: 1;
  min-width: 0;
}

.toast-title {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--color-text);
}

.toast-msg {
  font-size: 12px;
  color: var(--color-text-secondary);
  line-height: 1.4;
  word-break: break-all;
}

.toast-close-btn {
  background: transparent;
  border: none;
  color: var(--color-text-muted);
  cursor: pointer;
  padding: 4px;
  border-radius: var(--radius-sm);
}

.toast-close-btn:hover {
  color: var(--color-text);
  background: var(--bg-control-hover);
}

.toast-slide-enter-active,
.toast-slide-leave-active {
  transition: all 0.22s cubic-bezier(0.16, 1, 0.3, 1);
}

.toast-slide-enter-from,
.toast-slide-leave-to {
  opacity: 0;
  transform: translateX(24px);
}

/* ---- Split Workbench ---- */
.workbench-layout {
  display: flex;
  gap: 14px;
  flex: 1;
  min-height: 0;
  height: 100%;
  overflow: hidden;
}

/* ---- Left Master Panel ---- */
.workbench-master {
  width: 332px;
  min-width: 300px;
  flex-shrink: 0;
  height: 100%;
  display: flex;
  flex-direction: column;
  gap: 14px;
  background-color: var(--bg-surface);
  border: 1px solid var(--border-color);
  border-radius: var(--radius-lg);
  padding: 14px;
  overflow-y: auto;
  box-shadow: var(--shadow-card);
}

.master-section {
  display: flex;
  flex-direction: column;
  gap: 9px;
  padding-bottom: 14px;
  border-bottom: 1px solid var(--border-color);
}

.master-section-footer {
  border-bottom: none;
  padding-bottom: 0;
  margin-top: auto;
}

.section-head-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.section-heading {
  font-size: 12px;
  font-weight: 600;
  color: var(--color-text-muted);
}

.count-hint {
  font-size: 11.5px;
  color: var(--accent-light);
}

.inline-action-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 22px;
  padding: 0 6px;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  font-family: var(--font-sans);
  font-size: 11.5px;
  cursor: pointer;
}

.inline-action-btn:hover:not(:disabled) {
  background: var(--bg-control-hover);
  color: var(--color-text);
}

.env-path-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.env-path-item {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 6px 6px 6px 8px;
  background: var(--bg-control);
  border: 1px solid var(--border-control);
  border-radius: var(--radius-control);
}

.env-line {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 1;
  min-width: 0;
  background: transparent;
  border: none;
  color: inherit;
  text-align: left;
  cursor: pointer;
}

.env-icon {
  color: var(--accent-light);
  flex-shrink: 0;
}

.env-text-col {
  display: flex;
  flex-direction: column;
  min-width: 0;
  flex: 1;
}

.env-label {
  font-size: 11px;
  color: var(--color-text-muted);
  line-height: 1.3;
}

.env-value {
  font-size: 11.5px;
  color: var(--color-text-secondary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.btn-icon-sm {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  border: 1px solid transparent;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-muted);
  cursor: pointer;
  flex-shrink: 0;
}

.btn-icon-sm:hover {
  background: var(--bg-control-hover);
  color: var(--color-text);
}

.version-select {
  width: 100%;
  font-size: 12.5px;
}

.btn-full {
  width: 100%;
  height: 36px;
}

.btn-success {
  background-color: #107c41;
  color: #ffffff;
  border-color: rgba(255, 255, 255, 0.1);
}

.btn-success:hover:not(:disabled) {
  background-color: #15944f;
}

.btn-migrate {
  background-color: var(--accent-subtle);
  color: var(--accent-light);
  border-color: rgba(0, 120, 212, 0.42);
}

.btn-migrate:hover:not(:disabled) {
  background-color: var(--accent-subtle-hover);
  border-color: var(--accent);
  color: #ffffff;
}

.action-stack {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.quick-toggle {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12.5px;
  color: var(--color-text-secondary);
  cursor: pointer;
  padding: 2px 0;
}

.quick-toggle:hover {
  color: var(--color-text);
}

.winui-checkbox {
  width: 15px;
  height: 15px;
  accent-color: var(--accent);
  cursor: pointer;
  flex-shrink: 0;
}

/* ---- Right Detail Panel ---- */
.workbench-detail {
  flex: 1;
  min-width: 0;
  height: 100%;
  display: flex;
  flex-direction: column;
  background-color: var(--bg-surface);
  border: 1px solid var(--border-color);
  border-radius: var(--radius-lg);
  overflow: hidden;
  box-shadow: var(--shadow-card);
}

.detail-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 14px;
  border-bottom: 1px solid var(--border-color);
  flex-shrink: 0;
}

.search-input-box {
  display: flex;
  align-items: center;
  flex: 1;
  max-width: 420px;
  height: var(--control-height);
  background-color: var(--bg-control);
  border: 1px solid var(--border-control);
  border-radius: var(--radius-control);
  padding: 0 8px;
  transition: border-color var(--duration-fast) var(--ease-standard),
    background-color var(--duration-fast) var(--ease-standard);
}

.search-input-box:focus-within {
  border-color: var(--accent);
  background-color: var(--bg-control-active);
}

.search-box-icon {
  color: var(--color-text-muted);
  margin-right: 6px;
}

.search-text-input {
  flex: 1;
  min-width: 0;
  height: 100%;
  background: transparent;
  border: none;
  color: var(--color-text);
  font-family: var(--font-sans);
  font-size: 13px;
  outline: none;
}

.search-text-input::placeholder {
  color: var(--color-text-muted);
}

.btn-clear-search {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-muted);
  cursor: pointer;
}

.btn-clear-search:hover {
  background: var(--bg-control-hover);
  color: var(--color-text);
}

.filter-segments {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 5px;
  flex-shrink: 0;
}

.seg-divider {
  width: 1px;
  height: 16px;
  background: var(--divider);
  margin: 0 2px;
}

.order-hint {
  color: var(--level-success);
}

.filter-seg {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 28px;
  padding: 0 10px;
  background: transparent;
  border: 1px solid var(--border-control);
  border-radius: var(--radius-pill);
  color: var(--color-text-secondary);
  font-family: var(--font-sans);
  font-size: 12px;
  cursor: pointer;
  transition: var(--transition-fast);
}

.filter-seg:hover {
  background: var(--bg-control-hover);
  color: var(--color-text);
}

.filter-seg.active {
  background: var(--accent-subtle);
  border-color: rgba(0, 120, 212, 0.45);
  color: var(--accent-light);
}

.seg-count {
  font-family: var(--font-mono);
  font-size: 11.5px;
  color: var(--color-text-muted);
}

.filter-seg.active .seg-count {
  color: var(--accent-light);
}

.selection-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 6px 14px;
  background: var(--surface-1);
  border-bottom: 1px solid var(--border-color);
  flex-shrink: 0;
}

.selection-summary {
  font-size: 11.5px;
  color: var(--color-text-muted);
}

.selection-actions {
  display: flex;
  align-items: center;
  gap: 10px;
}

.text-btn {
  background: none;
  border: none;
  color: var(--accent-light);
  font-family: var(--font-sans);
  font-size: 12px;
  cursor: pointer;
}

.text-btn:hover {
  text-decoration: underline;
}

/* ---- Mod List ---- */
.mod-list-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 10px 14px;
}

.empty-state {
  height: 100%;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  text-align: center;
  padding: 32px;
}

.empty-icon-wrap {
  width: 52px;
  height: 52px;
  border-radius: 12px;
  background: var(--bg-control);
  border: 1px solid var(--border-control);
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--color-text-muted);
}

.empty-title {
  font-size: 14px;
  font-weight: 600;
  color: var(--color-text);
}

.empty-desc {
  max-width: 360px;
  font-size: 12.5px;
  color: var(--color-text-muted);
  line-height: 1.5;
}

.mod-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.mod-row {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 12px;
  border-radius: var(--radius-card);
  background-color: var(--bg-card);
  border: 1px solid var(--border-color);
  transition: background-color var(--duration-fast) var(--ease-standard),
    border-color var(--duration-fast) var(--ease-standard);
}

.mod-row:hover {
  background-color: var(--bg-card-hover);
  border-color: var(--stroke-2);
}

.mod-row.is-selected {
  border-color: rgba(0, 120, 212, 0.32);
  background-color: rgba(0, 120, 212, 0.06);
}

.mod-chk-wrap {
  display: flex;
  align-items: center;
  cursor: pointer;
}

.mod-icon-box {
  width: 30px;
  height: 30px;
  border-radius: 6px;
  background: var(--bg-control);
  border: 1px solid var(--border-control);
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  flex-shrink: 0;
}

.mod-icon-box img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.pack-icon-box {
  width: 42px;
  height: 42px;
  border-radius: 6px;
  background: var(--bg-control);
  border: 1px solid var(--border-control);
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  flex-shrink: 0;
  color: var(--color-text-secondary);
}

.pack-icon-box.is-shader {
  background: linear-gradient(135deg, rgba(255, 170, 0, 0.16), rgba(96, 205, 255, 0.16));
  border-color: rgba(255, 170, 0, 0.3);
  color: #ffca58;
}

.pixel-art-icon {
  width: 100%;
  height: 100%;
  object-fit: cover;
  image-rendering: pixelated;
}

.mc-styled-text {
  text-shadow: 0 1px 1px rgba(0, 0, 0, 0.45);
}

.pack-desc {
  font-size: 12px;
  color: var(--color-text-secondary);
  line-height: 1.45;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.mc-ver-badge {
  font-size: 10.5px;
  padding: 0 6px;
  border-radius: var(--radius-sm);
  background: var(--tone-info-weak);
  border: 1px solid var(--tone-info-stroke);
  color: var(--level-info);
  flex-shrink: 0;
}

.shader-feat-pill {
  font-size: 10.5px;
  padding: 1px 6px;
  border-radius: var(--radius-sm);
  background: var(--bg-control);
  border: 1px solid var(--border-control);
  color: var(--color-text-secondary);
}

.fallback-icon {
  font-size: 12px;
  font-weight: 700;
  color: var(--accent-light);
}

.mod-info {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.mod-title-line {
  display: flex;
  align-items: baseline;
  gap: 8px;
  min-width: 0;
}

.mod-name {
  font-size: 13.5px;
  font-weight: 600;
  color: var(--color-text);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.mod-ver {
  font-size: 11px;
  color: var(--color-text-secondary);
  background: var(--bg-control);
  padding: 0 6px;
  border-radius: var(--radius-sm);
  flex-shrink: 0;
}

.mod-id {
  font-size: 11px;
  color: var(--color-text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.mod-configs-line {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 5px;
}

.cfg-chip {
  font-size: 11px;
  padding: 1px 7px;
  border-radius: var(--radius-sm);
  background: var(--status-success-fill);
  border: 1px solid var(--status-success-stroke);
  color: var(--level-success);
  cursor: pointer;
  transition: var(--transition-fast);
}

.cfg-chip:hover {
  background: rgba(108, 203, 95, 0.22);
}

.cfg-more {
  font-size: 11px;
  color: var(--color-text-muted);
}

.no-config-text {
  font-size: 11.5px;
  color: var(--color-text-disabled);
}

.mod-right-col {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.matched-badge {
  font-size: 11px;
  font-weight: 600;
  padding: 2px 8px;
  border-radius: var(--radius-pill);
  background: var(--status-success-fill);
  border: 1px solid var(--status-success-stroke);
  color: var(--level-success);
}

.row-action-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border: 1px solid var(--border-control);
  border-radius: var(--radius-control);
  background: var(--bg-control);
  color: var(--color-text-secondary);
  cursor: pointer;
  transition: var(--transition-fast);
}

.row-action-btn:hover {
  background: var(--bg-control-hover);
  color: var(--color-text);
  border-color: var(--border-control-hover);
}
</style>
