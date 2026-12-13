<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import type { AppSettings } from '../types'
import SvgIcon from './SvgIcon.vue'
import { useFocusTrap } from '../utils/a11y'
import { selectFolder } from '../utils/wails'

const props = defineProps<{
  visible: boolean
  settings: AppSettings
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'save', payload: AppSettings): void
}>()

const boxRef = ref<HTMLElement | null>(null)
useFocusTrap(
  computed(() => props.visible),
  boxRef
)

const draft = ref<AppSettings>({ ...props.settings })

watch(
  () => props.visible,
  (val) => {
    if (val) {
      draft.value = { ...props.settings }
    }
  }
)

const browseFolder = async (field: 'mc_dir' | 'backup_dir') => {
  const title = field === 'mc_dir' ? '选择 .minecraft 目录' : '选择备份输出文件夹'
  const picked = await selectFolder(title)
  if (picked) {
    draft.value[field] = picked
  }
}

const handleSave = () => {
  emit('save', { ...draft.value })
  emit('close')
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
    <div v-if="visible" class="modal-overlay" @click.self="emit('close')">
      <div
        ref="boxRef"
        class="modal-box"
        role="dialog"
        aria-modal="true"
        aria-labelledby="settings-modal-title"
        tabindex="-1"
      >
        <div class="modal-header">
          <div class="header-title-group">
            <SvgIcon name="settings" :size="16" class="header-icon" />
            <h3 id="settings-modal-title" class="modal-title">软件设置</h3>
          </div>
          <button class="icon-close-btn" title="关闭" @click="emit('close')">
            <SvgIcon name="close" :size="14" />
          </button>
        </div>

        <div class="modal-body">
          <section class="settings-section">
            <h4 class="section-label">目录路径</h4>

            <div class="field-group">
              <label class="field-label">Minecraft 目录 (.minecraft)</label>
              <div class="path-input-row">
                <input
                  v-model="draft.mc_dir"
                  type="text"
                  class="input-control mono-font path-input"
                  placeholder="请选择 .minecraft 目录"
                />
                <button class="btn btn-secondary" @click="browseFolder('mc_dir')">
                  <SvgIcon name="folder" :size="14" />
                  <span>浏览</span>
                </button>
              </div>
            </div>

            <div class="field-group">
              <label class="field-label">备份输出文件夹</label>
              <div class="path-input-row">
                <input
                  v-model="draft.backup_dir"
                  type="text"
                  class="input-control mono-font path-input"
                  placeholder="请选择备份输出文件夹"
                />
                <button class="btn btn-secondary" @click="browseFolder('backup_dir')">
                  <SvgIcon name="folder" :size="14" />
                  <span>浏览</span>
                </button>
              </div>
            </div>
          </section>

          <section class="settings-section">
            <h4 class="section-label">备份高级选项</h4>

            <label class="toggle-card">
              <div class="toggle-info">
                <span class="toggle-title">备份地图缓存与投影数据</span>
                <span class="toggle-desc">
                  包含 Voxy LOD 缓存、Xaero 地图/路径点、Distant Horizons 服务器缓存与 Litematica 投影 (schematics)
                </span>
              </div>
              <input v-model="draft.backup_cache" type="checkbox" class="winui-checkbox" />
            </label>

            <label class="toggle-card">
              <div class="toggle-info">
                <span class="toggle-title">备份材质包 (resourcepacks)</span>
                <span class="toggle-desc">
                  将当前版本的材质包一并打包进备份压缩包（.zip 材质包自动采用存储模式以加速打包）
                </span>
              </div>
              <input v-model="draft.backup_resourcepacks" type="checkbox" class="winui-checkbox" />
            </label>

            <label class="toggle-card">
              <div class="toggle-info">
                <span class="toggle-title">备份光影包 (shaderpacks)</span>
                <span class="toggle-desc">
                  将当前版本的光影包及其光影参数配置文件 (.txt) 一并打包进备份压缩包
                </span>
              </div>
              <input v-model="draft.backup_shaderpacks" type="checkbox" class="winui-checkbox" />
            </label>

            <label class="toggle-card">
              <div class="toggle-info">
                <span class="toggle-title">备份投影文件 (schematics)</span>
                <span class="toggle-desc">
                  默认勾选 Litematica / WorldEdit 投影文件 (.litematic / .schem / .nbt)
                </span>
              </div>
              <input v-model="draft.backup_schematics" type="checkbox" class="winui-checkbox" />
            </label>

            <label class="toggle-card">
              <div class="toggle-info">
                <span class="toggle-title">大文件 (&gt;500MB) 优化</span>
                <span class="toggle-desc">
                  总大小超过 500MB 时自动切换高速压缩等级与大缓冲区，显著加快打包速度
                </span>
              </div>
              <input v-model="draft.cpu_ultra" type="checkbox" class="winui-checkbox" />
            </label>
          </section>
        </div>

        <div class="modal-footer">
          <button class="btn btn-secondary" @click="emit('close')">取消</button>
          <button class="btn btn-primary" data-autofocus @click="handleSave">保存设置</button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.modal-overlay {
  position: fixed;
  inset: 0;
  z-index: 9995;
  background-color: rgba(0, 0, 0, 0.54);
  backdrop-filter: blur(2px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
}

.modal-box {
  width: 100%;
  max-width: 520px;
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
  align-items: center;
  justify-content: space-between;
  padding: 16px 20px;
  border-bottom: 1px solid var(--border-color);
}

.header-title-group {
  display: flex;
  align-items: center;
  gap: 8px;
}

.header-icon {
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

.modal-body {
  padding: 18px 20px;
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.settings-section {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.section-label {
  font-size: 12px;
  font-weight: 600;
  color: var(--color-text-muted);
}

.field-group {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.field-label {
  font-size: 12.5px;
  color: var(--color-text-secondary);
}

.path-input-row {
  display: flex;
  gap: 8px;
}

.path-input {
  flex: 1;
  min-width: 0;
  font-size: 12px;
}

.toggle-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  padding: 12px 14px;
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  border-radius: var(--radius-card);
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-standard);
}

.toggle-card:hover {
  background: var(--bg-card-hover);
}

.toggle-info {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.toggle-title {
  font-size: 13px;
  font-weight: 500;
  color: var(--color-text);
}

.toggle-desc {
  font-size: 11.5px;
  color: var(--color-text-muted);
  line-height: 1.45;
}

.winui-checkbox {
  width: 18px;
  height: 18px;
  accent-color: var(--accent);
  cursor: pointer;
  flex-shrink: 0;
}

.modal-footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 14px 20px;
  border-top: 1px solid var(--border-color);
}
</style>
