<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import type { CrossVersionExecuteResult, CrossVersionPrepareResult } from '../types'
import SvgIcon from './SvgIcon.vue'
import { useFocusTrap } from '../utils/a11y'
import { renderMcText, stripMcCodes } from '../utils/mcText'
import { executeCrossVersionMigrate, prepareCrossVersionMigrate } from '../utils/wails'

const props = defineProps<{
  visible: boolean
  mcDir: string
  backupDir: string
  versions: string[]
  currentVersion: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'completed', res: CrossVersionExecuteResult): void
}>()

const boxRef = ref<HTMLElement | null>(null)
useFocusTrap(
  computed(() => props.visible),
  boxRef
)

const sourceVersion = ref('')
const targetVersion = ref('')
const activeTab = ref<'configs' | 'mapcaches' | 'keybinds' | 'resourcepacks' | 'shaderpacks' | 'schematics'>('configs')

const analyzing = ref(false)
const executing = ref(false)
const errorMsg = ref('')
const prep = ref<CrossVersionPrepareResult | null>(null)

const selectedConfigs = ref<Record<string, boolean>>({})
const selectedMapCaches = ref<Record<string, boolean>>({})
const syncKeybinds = ref(true)
const syncResourcePackOrder = ref(true)
const selectedResourcePacks = ref<Record<string, boolean>>({})
const selectedShaderPacks = ref<Record<string, boolean>>({})
const selectedSchematics = ref<Record<string, boolean>>({})
const createRollback = ref(true)

const formatBytes = (bytes: number) => {
  if (!bytes || bytes <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB']
  const i = Math.min(units.length - 1, Math.floor(Math.log(bytes) / Math.log(1024)))
  const val = bytes / Math.pow(1024, i)
  return `${val >= 100 || i === 0 ? Math.round(val) : val.toFixed(1)} ${units[i]}`
}

const initDefaults = () => {
  errorMsg.value = ''
  prep.value = null
  activeTab.value = 'configs'
  if (props.versions.length >= 2) {
    targetVersion.value = props.currentVersion || props.versions[0]
    const other = props.versions.find((v) => v !== targetVersion.value) || ''
    sourceVersion.value = other
    if (sourceVersion.value && targetVersion.value) {
      void runAnalyze()
    }
  } else {
    sourceVersion.value = props.versions[0] || ''
    targetVersion.value = ''
  }
}

watch(
  () => props.visible,
  (val) => {
    if (val) initDefaults()
  }
)

const runAnalyze = async () => {
  if (!props.mcDir) {
    errorMsg.value = '请先设置 Minecraft 目录'
    return
  }
  if (!sourceVersion.value || !targetVersion.value) {
    errorMsg.value = '请选择源版本与目标版本'
    return
  }
  if (sourceVersion.value === targetVersion.value) {
    errorMsg.value = '源版本与目标版本不能相同'
    return
  }

  analyzing.value = true
  errorMsg.value = ''
  prep.value = null

  try {
    const res = await prepareCrossVersionMigrate(props.mcDir, sourceVersion.value, targetVersion.value)
    prep.value = res

    const cfgMap: Record<string, boolean> = {}
    for (const item of res.config_items) {
      cfgMap[item.archive_rel] = item.default_checked
    }
    selectedConfigs.value = cfgMap

    const cacheMap: Record<string, boolean> = {}
    for (const c of res.map_caches || []) {
      cacheMap[c.folder_name] = !c.shared_dir && !c.exists_in_target
    }
    selectedMapCaches.value = cacheMap

    syncKeybinds.value = res.keybinds.available && res.keybinds.compatible && res.keybinds.diff_count > 0
    syncResourcePackOrder.value = Boolean(res.has_resourcepack_order)

    const resMap: Record<string, boolean> = {}
    for (const p of res.resource_packs.items) {
      resMap[p.name] = !p.exists_in_target
    }
    selectedResourcePacks.value = resMap

    const shMap: Record<string, boolean> = {}
    for (const p of res.shader_packs.items) {
      shMap[p.name] = p.is_config ? true : !p.exists_in_target
    }
    selectedShaderPacks.value = shMap

    const schemMap: Record<string, boolean> = {}
    for (const p of res.schematics?.items || []) {
      schemMap[p.name] = !p.exists_in_target
    }
    selectedSchematics.value = schemMap
  } catch (e: any) {
    errorMsg.value = e?.message || String(e)
  } finally {
    analyzing.value = false
  }
}

const swapVersions = () => {
  const tmp = sourceVersion.value
  sourceVersion.value = targetVersion.value
  targetVersion.value = tmp
  if (sourceVersion.value && targetVersion.value && sourceVersion.value !== targetVersion.value) {
    void runAnalyze()
  }
}

const selectedConfigList = computed(() =>
  Object.entries(selectedConfigs.value)
    .filter(([, v]) => v)
    .map(([k]) => k)
)

const selectedMapCacheList = computed(() =>
  Object.entries(selectedMapCaches.value)
    .filter(([, v]) => v)
    .map(([k]) => k)
)

const selectedResourceList = computed(() =>
  Object.entries(selectedResourcePacks.value)
    .filter(([, v]) => v)
    .map(([k]) => k)
)

const selectedShaderList = computed(() =>
  Object.entries(selectedShaderPacks.value)
    .filter(([, v]) => v)
    .map(([k]) => k)
)

const selectedSchematicsList = computed(() =>
  Object.entries(selectedSchematics.value)
    .filter(([, v]) => v)
    .map(([k]) => k)
)

const canExecute = computed(() => {
  if (!prep.value || analyzing.value || executing.value) return false
  const hasKeybinds = syncKeybinds.value && prep.value.keybinds.available && prep.value.keybinds.compatible
  const hasRPOrder = syncResourcePackOrder.value && prep.value.has_resourcepack_order
  return (
    selectedConfigList.value.length > 0 ||
    selectedMapCacheList.value.length > 0 ||
    hasKeybinds ||
    hasRPOrder ||
    selectedResourceList.value.length > 0 ||
    selectedShaderList.value.length > 0 ||
    selectedSchematicsList.value.length > 0
  )
})

const selectConfigsMode = (mode: 'pure' | 'all' | 'none') => {
  if (!prep.value) return
  const next: Record<string, boolean> = {}
  for (const item of prep.value.config_items) {
    if (mode === 'all') next[item.archive_rel] = true
    else if (mode === 'pure') next[item.archive_rel] = !item.is_cache
    else next[item.archive_rel] = false
  }
  selectedConfigs.value = next
}

const selectMapCachesMode = (mode: 'new' | 'all' | 'none') => {
  if (!prep.value) return
  const next: Record<string, boolean> = {}
  for (const c of prep.value.map_caches || []) {
    if (c.shared_dir) {
      next[c.folder_name] = false
    } else if (mode === 'all') {
      next[c.folder_name] = true
    } else if (mode === 'new') {
      next[c.folder_name] = !c.exists_in_target
    } else {
      next[c.folder_name] = false
    }
  }
  selectedMapCaches.value = next
}

const selectPacksMode = (group: 'resource' | 'shader' | 'schematics', mode: 'new' | 'all' | 'none') => {
  if (!prep.value) return
  const items =
    group === 'resource'
      ? prep.value.resource_packs.items
      : group === 'shader'
        ? prep.value.shader_packs.items
        : prep.value.schematics?.items || []
  const next: Record<string, boolean> = {}
  for (const p of items) {
    if (mode === 'all') next[p.name] = true
    else if (mode === 'new') next[p.name] = !p.exists_in_target
    else next[p.name] = false
  }
  if (group === 'resource') selectedResourcePacks.value = next
  else if (group === 'shader') selectedShaderPacks.value = next
  else selectedSchematics.value = next
}

const handleExecute = async () => {
  if (!prep.value || !canExecute.value) return
  executing.value = true
  errorMsg.value = ''
  try {
    const res = await executeCrossVersionMigrate(props.mcDir, {
      source_version: prep.value.source_version,
      target_version: prep.value.target_version,
      archive_rels: selectedConfigList.value,
      map_caches: selectedMapCacheList.value,
      sync_keybinds: syncKeybinds.value && prep.value.keybinds.available && prep.value.keybinds.compatible,
      sync_resourcepack_order: syncResourcePackOrder.value && prep.value.has_resourcepack_order,
      resource_packs: selectedResourceList.value,
      shader_packs: selectedShaderList.value,
      schematics: selectedSchematicsList.value,
      backup_dir: props.backupDir,
      create_rollback: createRollback.value,
    })
    emit('completed', res)
    emit('close')
  } catch (e: any) {
    errorMsg.value = e?.message || String(e)
  } finally {
    executing.value = false
  }
}

const onKeydown = (e: KeyboardEvent) => {
  if (props.visible && e.key === 'Escape' && !executing.value) {
    e.preventDefault()
    emit('close')
  }
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onUnmounted(() => window.removeEventListener('keydown', onKeydown))
</script>

<template>
  <Teleport to="body">
    <div v-if="visible" class="migrate-overlay" @click.self="!executing && emit('close')">
      <div
        ref="boxRef"
        class="migrate-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="migrate-title"
        tabindex="-1"
      >
        <!-- Header -->
        <div class="migrate-header">
          <div class="header-title-group">
            <SvgIcon name="layers" :size="17" class="header-icon" />
            <div>
              <h3 id="migrate-title" class="modal-title">跨版本配置与资源迁移</h3>
              <p class="header-sub">仅迁移源版本与目标版本共同存在的模组配置，可选同步按键、资源包与光影包</p>
            </div>
          </div>
          <button class="icon-close-btn" :disabled="executing" title="关闭 (Esc)" @click="emit('close')">
            <SvgIcon name="close" :size="14" />
          </button>
        </div>

        <!-- Version Picker Bar -->
        <div class="version-bar">
          <div class="ver-field">
            <label class="ver-label">源版本（旧版本）</label>
            <select v-model="sourceVersion" class="select-control mono-font" :disabled="analyzing || executing">
              <option value="">请选择源版本</option>
              <option v-for="v in versions" :key="`src-${v}`" :value="v">{{ v }}</option>
            </select>
          </div>

          <button class="swap-btn" title="交换源版本与目标版本" :disabled="analyzing || executing" @click="swapVersions">
            <SvgIcon name="arrow-right" :size="15" />
          </button>

          <div class="ver-field">
            <label class="ver-label">目标版本（新版本）</label>
            <select v-model="targetVersion" class="select-control mono-font" :disabled="analyzing || executing">
              <option value="">请选择目标版本</option>
              <option v-for="v in versions" :key="`dst-${v}`" :value="v">{{ v }}</option>
            </select>
          </div>

          <button
            class="btn btn-primary analyze-btn"
            :disabled="analyzing || executing || !sourceVersion || !targetVersion || sourceVersion === targetVersion"
            @click="runAnalyze"
          >
            <span v-if="analyzing" class="spinner-small" />
            <SvgIcon v-else name="search" :size="14" />
            <span>{{ analyzing ? '分析中...' : '对比分析' }}</span>
          </button>
        </div>

        <div v-if="errorMsg" class="error-banner">
          <SvgIcon name="alert-triangle" :size="15" />
          <span>{{ errorMsg }}</span>
        </div>

        <!-- Main Body -->
        <div class="migrate-body">
          <div v-if="versions.length < 2" class="empty-state">
            <p class="empty-title">至少需要 2 个已安装版本才能进行跨版本迁移</p>
            <p class="empty-desc">如在不同电脑间迁移，请使用左侧「备份选中配置」打包 ZIP 后，在目标电脑点击「还原指定备份」。</p>
          </div>

          <div v-else-if="analyzing" class="empty-state">
            <span class="spinner-small" style="--spinner-size: 22px" />
            <p class="empty-title">正在并发扫描两个版本的模组、按键、资源包与光影包...</p>
          </div>

          <template v-else-if="prep">
            <!-- Stats Bar -->
            <div class="stats-strip">
              <div class="stat-chip ok">
                <span class="stat-val mono-font">{{ prep.common_mod_count }}</span>
                <span class="stat-lbl">共同模组</span>
              </div>
              <div class="stat-chip muted">
                <span class="stat-val mono-font">{{ prep.source_only_count }}</span>
                <span class="stat-lbl">源独有（已排除）</span>
              </div>
              <div class="stat-chip muted">
                <span class="stat-val mono-font">{{ prep.target_only_count }}</span>
                <span class="stat-lbl">目标独有</span>
              </div>
              <div class="stat-chip info">
                <span class="stat-lbl">目标写入模式：{{ prep.target_isolated ? '版本隔离目录' : '全局 .minecraft 目录' }}</span>
              </div>
            </div>

            <!-- Tabs -->
            <div class="tab-bar" role="tablist">
              <button class="tab-btn" :class="{ active: activeTab === 'configs' }" @click="activeTab = 'configs'">
                共同模组配置 <span class="tab-badge mono-font">{{ selectedConfigList.length }}/{{ prep.config_items.length }}</span>
              </button>
              <button class="tab-btn" :class="{ active: activeTab === 'mapcaches' }" @click="activeTab = 'mapcaches'">
                地图缓存 (Voxy/Xaero/DH) <span class="tab-badge mono-font">{{ selectedMapCacheList.length }}/{{ prep.map_caches.length }}</span>
              </button>
              <button class="tab-btn" :class="{ active: activeTab === 'keybinds' }" @click="activeTab = 'keybinds'">
                模组按键 (options.txt)
                <span v-if="prep.keybinds.available && prep.keybinds.compatible" class="tab-badge mono-font">
                  {{ syncKeybinds ? `${prep.keybinds.diff_count} 差异` : '已关闭' }}
                </span>
              </button>
              <button class="tab-btn" :class="{ active: activeTab === 'resourcepacks' }" @click="activeTab = 'resourcepacks'">
                材质包 <span class="tab-badge mono-font">{{ selectedResourceList.length }}/{{ prep.resource_packs.items.length }}</span>
              </button>
              <button class="tab-btn" :class="{ active: activeTab === 'shaderpacks' }" @click="activeTab = 'shaderpacks'">
                光影包 <span class="tab-badge mono-font">{{ selectedShaderList.length }}/{{ prep.shader_packs.items.length }}</span>
              </button>
              <button class="tab-btn" :class="{ active: activeTab === 'schematics' }" @click="activeTab = 'schematics'">
                投影 <span class="tab-badge mono-font">{{ selectedSchematicsList.length }}/{{ prep.schematics?.items?.length || 0 }}</span>
              </button>
            </div>

            <!-- Tab 1: Common Mod Configs -->
            <div v-if="activeTab === 'configs'" class="tab-panel">
              <div class="panel-toolbar">
                <span class="panel-hint">已按共同模组 ID 求交集并自动去重；纯配置文件默认勾选，大体积缓存目录默认排除</span>
                <div class="toolbar-links">
                  <button class="link-btn" @click="selectConfigsMode('pure')">仅选纯配置</button>
                  <button class="link-btn" @click="selectConfigsMode('all')">全选</button>
                  <button class="link-btn" @click="selectConfigsMode('none')">清空</button>
                </div>
              </div>

              <div v-if="prep.config_items.length === 0" class="empty-state small">
                <p class="empty-title">共同模组在源版本中没有匹配到可迁移的配置文件</p>
              </div>
              <div v-else class="item-list">
                <label v-for="item in prep.config_items" :key="item.archive_rel" class="item-row">
                  <input v-model="selectedConfigs[item.archive_rel]" type="checkbox" class="winui-checkbox" />
                  <div class="item-info">
                    <div class="item-head">
                      <span class="item-title">{{ item.mod_names.join(' / ') }}</span>
                      <span class="item-path mono-font">{{ item.archive_rel }}</span>
                      <span v-if="item.risk_level === 'cache'" class="risk-tag cache">缓存目录</span>
                      <span v-else-if="item.risk_level === 'warn'" class="risk-tag warn">跨版本提示</span>
                      <span v-else class="risk-tag safe">推荐</span>
                    </div>
                    <div class="item-meta">
                      <span class="mono-font">{{ item.source_ver || '未知' }} → {{ item.target_ver || '未知' }}</span>
                      <span v-if="item.risk_note" class="risk-note"> · {{ item.risk_note }}</span>
                    </div>
                  </div>
                </label>
              </div>
            </div>

            <!-- Tab 2: Voxy / Xaero / Distant Horizons Map Caches -->
            <div v-else-if="activeTab === 'mapcaches'" class="tab-panel">
              <div class="cache-warning-banner">
                <SvgIcon name="warning" :size="14" />
                <span>迁移 Voxy、Xaero、Distant Horizons 地图缓存前请确保已关闭 Minecraft，避免 SQLite/LOD 数据库文件损坏。</span>
              </div>
              <div class="panel-toolbar">
                <span class="panel-hint">自动识别源版本下的 Xaero 地图/路径点、Voxy LOD 与 Distant Horizons 服务器缓存目录</span>
                <div class="toolbar-links">
                  <button class="link-btn" @click="selectMapCachesMode('new')">仅选目标缺失</button>
                  <button class="link-btn" @click="selectMapCachesMode('all')">全选</button>
                  <button class="link-btn" @click="selectMapCachesMode('none')">清空</button>
                </div>
              </div>
              <div v-if="!prep.map_caches || prep.map_caches.length === 0" class="empty-state small">
                <p class="empty-title">源版本未检测到 Voxy / Xaero / Distant Horizons 地图缓存目录</p>
              </div>
              <div v-else class="item-list">
                <label
                  v-for="c in prep.map_caches"
                  :key="c.folder_name"
                  class="item-row"
                  :class="{ 'is-disabled-row': c.shared_dir }"
                >
                  <input
                    v-model="selectedMapCaches[c.folder_name]"
                    type="checkbox"
                    class="winui-checkbox"
                    :disabled="c.shared_dir"
                  />
                  <div class="item-info">
                    <div class="item-head">
                      <span class="item-title">{{ c.family_label }}</span>
                      <span class="item-path mono-font">{{ c.folder_name }}</span>
                      <span v-if="c.shared_dir" class="risk-tag muted">共用全局目录</span>
                      <span v-else-if="c.exists_in_target" class="risk-tag warn">目标已存在</span>
                      <span v-else class="risk-tag safe">目标缺失</span>
                    </div>
                    <div class="item-meta mono-font">
                      {{ c.file_count }} 个文件 · {{ formatBytes(c.size) }}
                    </div>
                  </div>
                </label>
              </div>
            </div>

            <!-- Tab 3: Keybinds -->
            <div v-else-if="activeTab === 'keybinds'" class="tab-panel">
              <div class="keybind-card">
                <label class="keybind-toggle-row" :class="{ disabled: !prep.keybinds.available || !prep.keybinds.compatible }">
                  <input
                    v-model="syncKeybinds"
                    type="checkbox"
                    class="winui-checkbox"
                    :disabled="!prep.keybinds.available || !prep.keybinds.compatible"
                  />
                  <div class="keybind-info">
                    <div class="keybind-title">合并源版本 options.txt 中的模组/操作按键 (key_*)</div>
                    <div class="keybind-desc">{{ prep.keybinds.note }}</div>
                  </div>
                </label>

                <div v-if="prep.keybinds.available" class="keybind-stats">
                  <span>源按键总数：<strong class="mono-font">{{ prep.keybinds.source_count }}</strong></span>
                  <span>与目标差异：<strong class="mono-font">{{ prep.keybinds.diff_count }}</strong> 项</span>
                  <span v-if="prep.keybinds.source_data_ver">源 DataVersion：<strong class="mono-font">{{ prep.keybinds.source_data_ver }}</strong></span>
                </div>
              </div>
            </div>

            <!-- Tab 4: Resource Packs -->
            <div v-else-if="activeTab === 'resourcepacks'" class="tab-panel">
              <label v-if="prep.has_resourcepack_order" class="item-row rp-order-row">
                <input v-model="syncResourcePackOrder" type="checkbox" class="winui-checkbox" />
                <div class="item-info">
                  <div class="item-head">
                    <span class="item-title">同步 MC 材质包加载顺序 (options.txt)</span>
                    <span class="risk-tag safe">推荐</span>
                  </div>
                  <div class="item-meta">仅合并 resourcePacks / incompatibleResourcePacks，保留目标画质与语言设置</div>
                </div>
              </label>
              <div v-if="prep.resource_packs.shared_dir" class="empty-state small">
                <p class="empty-title">源版本与目标版本共用同一个 resourcepacks 目录，无需复制</p>
              </div>
              <template v-else>
                <div class="panel-toolbar">
                  <span class="panel-hint mono-font">{{ prep.resource_packs.source_dir }} → {{ prep.resource_packs.target_dir }}</span>
                  <div class="toolbar-links">
                    <button class="link-btn" @click="selectPacksMode('resource', 'new')">仅选目标缺失</button>
                    <button class="link-btn" @click="selectPacksMode('resource', 'all')">全选</button>
                    <button class="link-btn" @click="selectPacksMode('resource', 'none')">清空</button>
                  </div>
                </div>
                <div v-if="prep.resource_packs.items.length === 0" class="empty-state small">
                  <p class="empty-title">源版本未找到资源包</p>
                </div>
                <div v-else class="item-list">
                  <label v-for="p in prep.resource_packs.items" :key="p.name" class="item-row">
                    <input v-model="selectedResourcePacks[p.name]" type="checkbox" class="winui-checkbox" />
                    <div class="pack-thumb">
                      <img
                        v-if="p.icon"
                        :src="`data:image/png;base64,${p.icon}`"
                        :alt="stripMcCodes(p.display_name || p.name)"
                        class="pixel-thumb"
                      />
                      <SvgIcon v-else :name="p.is_dir ? 'folder' : 'archive'" :size="15" />
                    </div>
                    <div class="item-info">
                      <div class="item-head">
                        <span class="item-title mc-text" v-html="renderMcText(p.display_name || p.name)" />
                        <span v-if="p.mc_version" class="risk-tag info-tag mono-font">MC {{ p.mc_version }}</span>
                        <span v-if="p.is_dir" class="risk-tag muted">文件夹</span>
                        <span v-if="p.exists_in_target" class="risk-tag warn">目标已存在</span>
                      </div>
                      <div v-if="p.description" class="pack-desc-sm mc-text" v-html="renderMcText(p.description)" />
                      <div class="item-meta mono-font">{{ p.name }} · {{ formatBytes(p.size) }}</div>
                    </div>
                  </label>
                </div>
              </template>
            </div>

            <!-- Tab 5: Shader Packs -->
            <div v-else-if="activeTab === 'shaderpacks'" class="tab-panel">
              <div v-if="prep.shader_packs.shared_dir" class="empty-state small">
                <p class="empty-title">源版本与目标版本共用同一个 shaderpacks 目录，无需复制</p>
              </div>
              <template v-else>
                <div class="panel-toolbar">
                  <span class="panel-hint mono-font">{{ prep.shader_packs.source_dir }} → {{ prep.shader_packs.target_dir }}</span>
                  <div class="toolbar-links">
                    <button class="link-btn" @click="selectPacksMode('shader', 'new')">仅选目标缺失</button>
                    <button class="link-btn" @click="selectPacksMode('shader', 'all')">全选</button>
                    <button class="link-btn" @click="selectPacksMode('shader', 'none')">清空</button>
                  </div>
                </div>
                <div v-if="prep.shader_packs.items.length === 0" class="empty-state small">
                  <p class="empty-title">源版本未找到光影包</p>
                </div>
                <div v-else class="item-list">
                  <label v-for="p in prep.shader_packs.items" :key="p.name" class="item-row">
                    <input v-model="selectedShaderPacks[p.name]" type="checkbox" class="winui-checkbox" />
                    <div class="pack-thumb" :class="{ 'shader-thumb': !p.is_config }">
                      <img
                        v-if="p.icon"
                        :src="`data:image/png;base64,${p.icon}`"
                        :alt="stripMcCodes(p.display_name || p.name)"
                        class="pixel-thumb"
                      />
                      <SvgIcon v-else :name="p.is_config ? 'file-text' : 'zap'" :size="15" />
                    </div>
                    <div class="item-info">
                      <div class="item-head">
                        <span class="item-title mc-text" v-html="renderMcText(p.display_name || p.name)" />
                        <span v-if="p.is_config" class="risk-tag safe">光影配置</span>
                        <span v-else-if="p.is_dir" class="risk-tag muted">文件夹</span>
                        <span v-for="feat in p.features || []" :key="feat" class="risk-tag muted">{{ feat }}</span>
                        <span v-if="p.exists_in_target" class="risk-tag warn">目标已存在</span>
                      </div>
                      <div v-if="p.description" class="pack-desc-sm mc-text" v-html="renderMcText(p.description)" />
                      <div class="item-meta mono-font">{{ formatBytes(p.size) }}</div>
                    </div>
                  </label>
                </div>
              </template>
            </div>

            <!-- Tab 6: Schematics -->
            <div v-else-if="activeTab === 'schematics'" class="tab-panel">
              <div v-if="prep.schematics?.shared_dir" class="empty-state small">
                <p class="empty-title">源版本与目标版本共用同一个 schematics 投影目录，无需复制</p>
              </div>
              <template v-else>
                <div class="panel-toolbar">
                  <span class="panel-hint mono-font">{{ prep.schematics?.source_dir }} → {{ prep.schematics?.target_dir }}</span>
                  <div class="toolbar-links">
                    <button class="link-btn" @click="selectPacksMode('schematics', 'new')">仅选目标缺失</button>
                    <button class="link-btn" @click="selectPacksMode('schematics', 'all')">全选</button>
                    <button class="link-btn" @click="selectPacksMode('schematics', 'none')">清空</button>
                  </div>
                </div>
                <div v-if="!prep.schematics?.items || prep.schematics.items.length === 0" class="empty-state small">
                  <p class="empty-title">源版本未找到投影文件 (.litematic / .schem)</p>
                </div>
                <div v-else class="item-list">
                  <label v-for="p in prep.schematics.items" :key="p.name" class="item-row">
                    <input v-model="selectedSchematics[p.name]" type="checkbox" class="winui-checkbox" />
                    <div class="item-info">
                      <div class="item-head">
                        <span class="item-title mono-font">{{ p.name }}</span>
                        <span v-if="p.is_dir" class="risk-tag muted">文件夹</span>
                        <span v-if="p.exists_in_target" class="risk-tag warn">目标已存在</span>
                      </div>
                      <div class="item-meta mono-font">{{ formatBytes(p.size) }}</div>
                    </div>
                  </label>
                </div>
              </template>
            </div>
          </template>
        </div>

        <!-- Footer -->
        <div class="migrate-footer">
          <label class="rollback-check" title="覆盖目标版本现有配置前，自动打包一份回滚快照至备份目录/_rollback">
            <input v-model="createRollback" type="checkbox" class="winui-checkbox" />
            <span>覆盖前自动备份目标旧配置（可回滚）</span>
          </label>

          <div class="footer-actions">
            <button class="btn btn-secondary" :disabled="executing" @click="emit('close')">取消</button>
            <button class="btn btn-primary" :disabled="!canExecute" @click="handleExecute">
              <span v-if="executing" class="spinner-small" />
              <span>{{ executing ? '正在迁移...' : '开始跨版本迁移' }}</span>
            </button>
          </div>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.migrate-overlay {
  position: fixed;
  inset: 0;
  z-index: 9995;
  background-color: rgba(0, 0, 0, 0.58);
  backdrop-filter: blur(2px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: clamp(16px, 3vh, 36px) clamp(16px, 4vw, 64px);
}

.migrate-dialog {
  width: 100%;
  height: 100%;
  max-width: 1200px;
  max-height: 860px;
  background-color: #272727;
  border: 1px solid rgba(255, 255, 255, 0.1);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-dialog);
  display: flex;
  flex-direction: column;
  overflow: hidden;
  outline: none;
}

.migrate-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  padding: 14px 18px;
  background-color: #2b2b2b;
  border-bottom: 1px solid var(--border-color);
  flex-shrink: 0;
}

.header-title-group {
  display: flex;
  align-items: flex-start;
  gap: 10px;
}

.header-icon {
  color: var(--accent-light);
  margin-top: 2px;
}

.header-sub {
  font-size: 12px;
  color: var(--color-text-muted);
  margin-top: 2px;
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

.icon-close-btn:hover:not(:disabled) {
  background: var(--bg-control-hover);
  color: var(--color-text);
}

.version-bar {
  display: flex;
  align-items: flex-end;
  gap: 10px;
  padding: 12px 18px;
  background-color: #232323;
  border-bottom: 1px solid var(--border-color);
  flex-shrink: 0;
}

.ver-field {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.ver-label {
  font-size: 11.5px;
  color: var(--color-text-muted);
}

.swap-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: var(--control-height);
  border: 1px solid var(--border-control);
  border-radius: var(--radius-control);
  background: var(--bg-control);
  color: var(--accent-light);
  cursor: pointer;
  flex-shrink: 0;
}

.swap-btn:hover:not(:disabled) {
  background: var(--bg-control-hover);
}

.analyze-btn {
  flex-shrink: 0;
}

.error-banner {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 10px 18px 0;
  padding: 9px 12px;
  border-radius: var(--radius-control);
  background: var(--status-error-fill);
  border: 1px solid var(--status-error-stroke);
  color: var(--level-error);
  font-size: 12.5px;
}

.migrate-body {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  padding: 12px 18px;
  gap: 12px;
  overflow: hidden;
}

.stats-strip {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  flex-shrink: 0;
}

.stat-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  border-radius: var(--radius-pill);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  font-size: 12px;
}

.stat-chip.ok .stat-val {
  color: var(--level-success);
  font-weight: 600;
}

.stat-chip.muted .stat-val {
  color: var(--color-text-muted);
  font-weight: 600;
}

.stat-chip.info {
  margin-left: auto;
  background: var(--tone-info-weak);
  border-color: var(--tone-info-stroke);
  color: var(--level-info);
}

.stat-lbl {
  color: var(--color-text-secondary);
}

.tab-bar {
  display: flex;
  gap: 6px;
  border-bottom: 1px solid var(--border-color);
  padding-bottom: 8px;
  flex-shrink: 0;
}

.tab-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 30px;
  padding: 0 12px;
  border: 1px solid var(--border-control);
  border-radius: var(--radius-pill);
  background: transparent;
  color: var(--color-text-secondary);
  font-family: var(--font-sans);
  font-size: 12.5px;
  cursor: pointer;
}

.tab-btn:hover {
  background: var(--bg-control-hover);
  color: var(--color-text);
}

.tab-btn.active {
  background: var(--accent-subtle);
  border-color: rgba(0, 120, 212, 0.45);
  color: var(--accent-light);
  font-weight: 600;
}

.tab-badge {
  font-size: 11px;
  color: var(--color-text-muted);
}

.tab-btn.active .tab-badge {
  color: var(--accent-light);
}

.tab-panel {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
  overflow: hidden;
}

.panel-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-shrink: 0;
}

.panel-hint {
  font-size: 11.5px;
  color: var(--color-text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.toolbar-links {
  display: flex;
  gap: 10px;
  flex-shrink: 0;
}

.link-btn {
  background: none;
  border: none;
  color: var(--accent-light);
  font-size: 12px;
  cursor: pointer;
}

.link-btn:hover {
  text-decoration: underline;
}

.item-list {
  flex: 1;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding-right: 4px;
}

.item-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 12px;
  border-radius: var(--radius-control);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  cursor: pointer;
}

.item-row:hover {
  background: var(--bg-card-hover);
}

.item-info {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.item-head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}

.item-title {
  font-size: 13px;
  font-weight: 500;
  color: var(--color-text);
}

.item-path {
  font-size: 11.5px;
  color: var(--color-text-secondary);
  background: var(--bg-control);
  padding: 0 6px;
  border-radius: var(--radius-xs);
}

.risk-tag {
  font-size: 10.5px;
  padding: 0 6px;
  border-radius: var(--radius-pill);
}

.risk-tag.safe {
  background: var(--status-success-fill);
  color: var(--level-success);
}

.risk-tag.warn {
  background: var(--status-warning-fill);
  color: var(--level-warning);
}

.risk-tag.cache {
  background: var(--status-error-fill);
  color: var(--level-error);
}

.risk-tag.muted {
  background: var(--bg-control);
  color: var(--color-text-muted);
}

.item-meta {
  font-size: 11.5px;
  color: var(--color-text-muted);
}

.risk-note {
  color: var(--color-text-secondary);
}

.cache-warning-banner {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  border-radius: var(--radius-control);
  background: var(--status-warning-fill);
  border: 1px solid var(--status-warning-stroke);
  color: var(--level-warning);
  font-size: 12px;
  flex-shrink: 0;
}

.is-disabled-row {
  opacity: 0.55;
  cursor: not-allowed;
}

.pack-thumb {
  width: 34px;
  height: 34px;
  border-radius: 5px;
  background: var(--bg-control);
  border: 1px solid var(--border-control);
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  flex-shrink: 0;
  color: var(--color-text-secondary);
}

.pack-thumb.shader-thumb {
  background: linear-gradient(135deg, rgba(255, 170, 0, 0.16), rgba(96, 205, 255, 0.16));
  border-color: rgba(255, 170, 0, 0.3);
  color: #ffca58;
}

.pixel-thumb {
  width: 100%;
  height: 100%;
  object-fit: cover;
  image-rendering: pixelated;
}

.mc-text {
  text-shadow: 0 1px 1px rgba(0, 0, 0, 0.45);
}

.pack-desc-sm {
  font-size: 11.5px;
  color: var(--color-text-secondary);
  line-height: 1.4;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.risk-tag.info-tag {
  background: var(--tone-info-weak);
  color: var(--level-info);
}

.keybind-card {
  padding: 16px;
  border-radius: var(--radius-card);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.keybind-toggle-row {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  cursor: pointer;
}

.keybind-toggle-row.disabled {
  opacity: 0.55;
  cursor: not-allowed;
}

.keybind-title {
  font-size: 13.5px;
  font-weight: 600;
  color: var(--color-text);
}

.keybind-desc {
  font-size: 12px;
  color: var(--color-text-secondary);
  margin-top: 3px;
}

.keybind-stats {
  display: flex;
  gap: 18px;
  font-size: 12px;
  color: var(--color-text-muted);
  padding-top: 10px;
  border-top: 1px solid var(--border-color);
}

.empty-state {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  text-align: center;
  color: var(--color-text-muted);
}

.empty-title {
  font-size: 13.5px;
  font-weight: 500;
  color: var(--color-text-secondary);
}

.empty-desc {
  max-width: 460px;
  font-size: 12px;
  line-height: 1.5;
}

.winui-checkbox {
  width: 16px;
  height: 16px;
  accent-color: var(--accent);
  cursor: pointer;
  flex-shrink: 0;
}

.migrate-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 18px;
  background-color: #2b2b2b;
  border-top: 1px solid var(--border-color);
  flex-shrink: 0;
}

.rollback-check {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12.5px;
  color: var(--color-text-secondary);
  cursor: pointer;
}

.footer-actions {
  display: flex;
  gap: 8px;
}
</style>
