<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import type { PrepareRestoreResult } from '../types'
import SvgIcon from './SvgIcon.vue'
import { useFocusTrap } from '../utils/a11y'

const props = defineProps<{
  visible: boolean
  data: PrepareRestoreResult | null
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'confirm', approvedFiles: string[]): void
}>()

const boxRef = ref<HTMLElement | null>(null)
useFocusTrap(
  computed(() => props.visible),
  boxRef
)

const selectedMismatched = ref<Record<string, boolean>>({})
const selectedExtras = ref<Record<string, boolean>>({})
const restoreRPOrder = ref(true)

const uniqueMismatched = computed(() => {
  if (!props.data?.mismatched_mods) return []
  const byRel = new Map<string, { mod_names: string[]; backup_ver: string; target_ver: string; src_rel: string; is_cache: boolean }>()
  for (const m of props.data.mismatched_mods) {
    const existing = byRel.get(m.src_rel)
    if (existing) {
      if (!existing.mod_names.includes(m.mod_name)) existing.mod_names.push(m.mod_name)
    } else {
      byRel.set(m.src_rel, {
        mod_names: [m.mod_name],
        backup_ver: m.backup_ver,
        target_ver: m.target_ver,
        src_rel: m.src_rel,
        is_cache: !m.src_rel.startsWith('config/'),
      })
    }
  }
  return Array.from(byRel.values())
})

watch(
  () => props.data,
  (val) => {
    const map: Record<string, boolean> = {}
    if (val?.mismatched_mods) {
      val.mismatched_mods.forEach((m) => {
        map[m.src_rel] = m.src_rel.startsWith('config/')
      })
    }
    selectedMismatched.value = map

    const extMap: Record<string, boolean> = {}
    val?.map_caches?.forEach((c) => {
      extMap[c.src_rel] = true
    })
    val?.resource_packs?.forEach((r) => {
      extMap[r.src_rel] = true
    })
    val?.shader_packs?.forEach((s) => {
      extMap[s.src_rel] = true
    })
    val?.schematics?.forEach((sc) => {
      extMap[sc.src_rel] = true
    })
    selectedExtras.value = extMap
    restoreRPOrder.value = Boolean(val?.has_resourcepack_order)
  },
  { immediate: true }
)

const zipFileName = computed(() => {
  if (!props.data?.zip_path) return ''
  const parts = props.data.zip_path.replace(/\\/g, '/').split('/')
  return parts[parts.length - 1] || props.data.zip_path
})

const approvedList = computed(() => {
  if (!props.data) return []
  const out = new Set<string>(props.data.ready_files)
  for (const m of uniqueMismatched.value) {
    if (selectedMismatched.value[m.src_rel]) {
      out.add(m.src_rel)
    }
  }
  for (const [rel, checked] of Object.entries(selectedExtras.value)) {
    if (checked) out.add(rel)
  }
  if (props.data.has_resourcepack_order && restoreRPOrder.value) {
    out.add('__resourcepacks_order__')
  }
  return Array.from(out)
})

const toggleAllMismatched = (checked: boolean) => {
  if (!props.data) return
  const next: Record<string, boolean> = {}
  for (const m of props.data.mismatched_mods) {
    next[m.src_rel] = checked
  }
  selectedMismatched.value = next
}

const handleConfirm = () => {
  emit('confirm', approvedList.value)
}

const onKeydown = (e: KeyboardEvent) => {
  if (props.visible && e.key === 'Escape') {
    e.preventDefault()
    emit('close')
  }
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onUnmounted(() => window.removeEventListener('keydown', onKeydown))
</script>

<template>
  <Teleport to="body">
    <div v-if="visible && data" class="modal-overlay" @click.self="emit('close')">
      <div
        ref="boxRef"
        class="modal-box"
        role="dialog"
        aria-modal="true"
        aria-labelledby="restore-review-title"
        tabindex="-1"
      >
        <div class="modal-header">
          <div class="header-title-group">
            <SvgIcon name="restore" :size="16" class="header-icon" />
            <div>
              <h3 id="restore-review-title" class="modal-title">还原兼容性确认</h3>
              <p class="header-sub mono-font">{{ zipFileName }}</p>
            </div>
          </div>
          <button class="icon-close-btn" title="关闭" @click="emit('close')">
            <SvgIcon name="close" :size="14" />
          </button>
        </div>

        <div class="modal-body">
          <div v-if="data.legacy" class="notice-banner warning">
            <SvgIcon name="warning" :size="15" />
            <span>该备份未包含模组元数据清单 (backup_manifest.json)，将直接全量覆盖还原共 {{ data.ready_files.length }} 个文件。</span>
          </div>

          <template v-else>
            <div class="summary-grid">
              <div class="summary-pill ok">
                <span class="pill-num mono-font">{{ data.ready_files.length }}</span>
                <span class="pill-label">版本匹配（直接还原）</span>
              </div>
              <div class="summary-pill warn">
                <span class="pill-num mono-font">{{ data.mismatched_mods.length }}</span>
                <span class="pill-label">版本不一致</span>
              </div>
              <div class="summary-pill muted">
                <span class="pill-num mono-font">{{ data.skipped_mods.length }}</span>
                <span class="pill-label">未安装（已跳过）</span>
              </div>
            </div>

            <div v-if="data.mismatched_mods.length > 0" class="review-section">
              <div class="section-head">
                <span class="section-title">版本不一致的模组（勾选要强制还原的项目）</span>
                <div class="section-actions">
                  <button class="link-btn" @click="toggleAllMismatched(true)">全选</button>
                  <button class="link-btn" @click="toggleAllMismatched(false)">全不选</button>
                </div>
              </div>
              <div class="review-list">
                <label v-for="m in uniqueMismatched" :key="m.src_rel" class="mismatch-row">
                  <input v-model="selectedMismatched[m.src_rel]" type="checkbox" class="winui-checkbox" />
                  <div class="mismatch-info">
                    <div class="mismatch-name">
                      {{ m.mod_names.join(' / ') }}
                      <span v-if="m.is_cache" class="cache-tag">缓存目录</span>
                    </div>
                    <div class="mismatch-meta mono-font">
                      备份: {{ m.backup_ver || '未知' }} → 当前: {{ m.target_ver || '未知' }} · {{ m.src_rel }}
                    </div>
                  </div>
                </label>
              </div>
            </div>

            <div v-if="data.map_caches && data.map_caches.length > 0" class="review-section">
              <div class="section-head">
                <span class="section-title">地图缓存 (Voxy / Xaero / Distant Horizons)</span>
              </div>
              <div class="review-list">
                <label v-for="c in data.map_caches" :key="c.src_rel" class="mismatch-row">
                  <input v-model="selectedExtras[c.src_rel]" type="checkbox" class="winui-checkbox" />
                  <div class="mismatch-info">
                    <div class="mismatch-name">{{ c.label }}</div>
                    <div class="mismatch-meta mono-font">{{ c.src_rel }}</div>
                  </div>
                </label>
              </div>
            </div>

            <div v-if="data.resource_packs && data.resource_packs.length > 0" class="review-section">
              <div class="section-head">
                <span class="section-title">材质包 ({{ data.resource_packs.length }} 项)</span>
              </div>
              <label v-if="data.has_resourcepack_order" class="mismatch-row">
                <input v-model="restoreRPOrder" type="checkbox" class="winui-checkbox" />
                <div class="mismatch-info">
                  <div class="mismatch-name">同步还原 MC 材质包加载顺序 (options.txt)</div>
                  <div class="mismatch-meta">仅更新 resourcePacks / incompatibleResourcePacks，不覆盖其他原版设置</div>
                </div>
              </label>
              <div class="review-list">
                <label v-for="r in data.resource_packs" :key="r.src_rel" class="mismatch-row">
                  <input v-model="selectedExtras[r.src_rel]" type="checkbox" class="winui-checkbox" />
                  <div class="mismatch-info">
                    <div class="mismatch-name mono-font">{{ r.label }}</div>
                  </div>
                </label>
              </div>
            </div>

            <div v-if="data.shader_packs && data.shader_packs.length > 0" class="review-section">
              <div class="section-head">
                <span class="section-title">光影包 ({{ data.shader_packs.length }} 项)</span>
              </div>
              <div class="review-list">
                <label v-for="s in data.shader_packs" :key="s.src_rel" class="mismatch-row">
                  <input v-model="selectedExtras[s.src_rel]" type="checkbox" class="winui-checkbox" />
                  <div class="mismatch-info">
                    <div class="mismatch-name mono-font">{{ s.label }}</div>
                  </div>
                </label>
              </div>
            </div>

            <div v-if="data.schematics && data.schematics.length > 0" class="review-section">
              <div class="section-head">
                <span class="section-title">投影文件 ({{ data.schematics.length }} 项)</span>
              </div>
              <div class="review-list">
                <label v-for="sc in data.schematics" :key="sc.src_rel" class="mismatch-row">
                  <input v-model="selectedExtras[sc.src_rel]" type="checkbox" class="winui-checkbox" />
                  <div class="mismatch-info">
                    <div class="mismatch-name mono-font">{{ sc.label }}</div>
                  </div>
                </label>
              </div>
            </div>

            <div v-if="data.skipped_mods.length > 0" class="review-section">
              <div class="section-head">
                <span class="section-title">目标版本未安装，将自动跳过以下模组</span>
              </div>
              <div class="skipped-tags">
                <span v-for="s in data.skipped_mods" :key="s.mod_id" class="skipped-tag">
                  {{ s.mod_name }}
                </span>
              </div>
            </div>
          </template>
        </div>

        <div class="modal-footer">
          <span class="footer-hint">即将还原 {{ approvedList.length }} 项配置</span>
          <div class="footer-btns">
            <button class="btn btn-secondary" @click="emit('close')">取消</button>
            <button
              class="btn btn-primary"
              :disabled="approvedList.length === 0"
              data-autofocus
              @click="handleConfirm"
            >
              确认覆盖还原
            </button>
          </div>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.modal-overlay {
  position: fixed;
  inset: 0;
  z-index: 9996;
  background-color: rgba(0, 0, 0, 0.56);
  backdrop-filter: blur(2px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
}

.modal-box {
  width: 100%;
  max-width: 560px;
  max-height: 82vh;
  background-color: #2c2c2c;
  border: 1px solid rgba(255, 255, 255, 0.1);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-dialog);
  display: flex;
  flex-direction: column;
  outline: none;
}

.modal-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  padding: 16px 20px;
  border-bottom: 1px solid var(--border-color);
}

.header-title-group {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  min-width: 0;
}

.header-icon {
  color: var(--level-success);
  margin-top: 2px;
}

.header-sub {
  font-size: 11.5px;
  color: var(--color-text-muted);
  margin-top: 2px;
  word-break: break-all;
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

.modal-body {
  padding: 16px 20px;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.notice-banner {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 12px 14px;
  border-radius: var(--radius-control);
  font-size: 12.5px;
  line-height: 1.5;
}

.notice-banner.warning {
  background: var(--status-warning-fill);
  border: 1px solid var(--status-warning-stroke);
  color: var(--level-warning);
}

.summary-grid {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 8px;
}

.summary-pill {
  padding: 10px 12px;
  border-radius: var(--radius-control);
  border: 1px solid var(--border-color);
  background: var(--bg-card);
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.summary-pill.ok .pill-num {
  color: var(--level-success);
}

.summary-pill.warn .pill-num {
  color: var(--level-warning);
}

.summary-pill.muted .pill-num {
  color: var(--color-text-muted);
}

.pill-num {
  font-size: 18px;
  font-weight: 600;
}

.pill-label {
  font-size: 11.5px;
  color: var(--color-text-secondary);
}

.review-section {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.section-title {
  font-size: 12px;
  font-weight: 600;
  color: var(--color-text-secondary);
}

.section-actions {
  display: flex;
  gap: 8px;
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

.review-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-height: 200px;
  overflow-y: auto;
}

.mismatch-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 10px;
  border-radius: var(--radius-control);
  background: var(--surface-2);
  border: 1px solid var(--border-color);
  cursor: pointer;
}

.mismatch-row:hover {
  background: var(--surface-3);
}

.mismatch-info {
  min-width: 0;
  flex: 1;
}

.mismatch-name {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
  font-weight: 500;
  color: var(--color-text);
}

.cache-tag {
  font-size: 10.5px;
  padding: 0 5px;
  border-radius: var(--radius-xs);
  background: var(--status-warning-fill);
  border: 1px solid var(--status-warning-stroke);
  color: var(--level-warning);
}

.mismatch-meta {
  font-size: 11px;
  color: var(--color-text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.winui-checkbox {
  width: 16px;
  height: 16px;
  accent-color: var(--accent);
  cursor: pointer;
  flex-shrink: 0;
}

.skipped-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.skipped-tag {
  font-size: 11.5px;
  padding: 2px 8px;
  border-radius: var(--radius-pill);
  background: var(--bg-control);
  border: 1px solid var(--border-control);
  color: var(--color-text-muted);
}

.modal-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 14px 20px;
  border-top: 1px solid var(--border-color);
}

.footer-hint {
  font-size: 12px;
  color: var(--color-text-muted);
}

.footer-btns {
  display: flex;
  gap: 8px;
}
</style>
