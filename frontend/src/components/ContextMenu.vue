<script setup lang="ts">
import { computed, onMounted, onUnmounted } from 'vue'
import type { ModInfo } from '../types'
import SvgIcon from './SvgIcon.vue'

const props = defineProps<{
  visible: boolean
  x: number
  y: number
  mod: ModInfo | null
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'locate-jar', mod: ModInfo): void
  (e: 'view-config', mod: ModInfo, relPath?: string): void
  (e: 'open-config', mod: ModInfo, relPath: string): void
}>()

const menuStyle = computed(() => {
  const menuW = 240
  const itemCount = 1 + (props.mod?.configs?.length || 0)
  const menuH = 16 + itemCount * 32 + (props.mod?.configs?.length ? 9 : 0)
  const left = Math.min(props.x, Math.max(8, window.innerWidth - menuW - 8))
  const top = Math.min(props.y, Math.max(8, window.innerHeight - menuH - 8))
  return {
    left: `${left}px`,
    top: `${top}px`,
  }
})

const formatConfigLabel = (cfg: string) => {
  if (cfg.startsWith('../') || cfg.startsWith('../../')) {
    return cfg.replace(/^(\.\.\/)+/, '')
  }
  return `config/${cfg}`
}

const onKeydown = (e: KeyboardEvent) => {
  if (props.visible && e.key === 'Escape') {
    emit('close')
  }
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onUnmounted(() => window.removeEventListener('keydown', onKeydown))
</script>

<template>
  <Teleport to="body">
    <div v-if="visible && mod" class="ctx-backdrop" @click="emit('close')" @contextmenu.prevent="emit('close')">
      <div class="ctx-menu" :style="menuStyle" role="menu" @click.stop>
        <button class="ctx-item" role="menuitem" @click="emit('locate-jar', mod); emit('close')">
          <SvgIcon name="folder" :size="14" />
          <span>定位 JAR 文件</span>
        </button>

        <template v-if="mod.configs && mod.configs.length > 0">
          <div class="ctx-sep" />
          <button
            class="ctx-item ctx-item-viewer"
            role="menuitem"
            @click="emit('view-config', mod, mod.configs[0]); emit('close')"
          >
            <SvgIcon name="eye" :size="14" />
            <span>内置查看配置文件</span>
          </button>
          <div class="ctx-sep" />
          <button
            v-for="cfg in mod.configs"
            :key="cfg"
            class="ctx-item ctx-item-config"
            role="menuitem"
            @click="emit('open-config', mod, cfg); emit('close')"
          >
            <SvgIcon name="file-text" :size="14" />
            <span class="ctx-label mono-font">资源管理器: {{ formatConfigLabel(cfg) }}</span>
          </button>
        </template>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.ctx-backdrop {
  position: fixed;
  inset: 0;
  z-index: 9990;
}

.ctx-menu {
  position: fixed;
  min-width: 210px;
  max-width: 300px;
  background-color: #2c2c2c;
  border: 1px solid rgba(255, 255, 255, 0.1);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-flyout);
  padding: 4px;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.ctx-item {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  height: 30px;
  padding: 0 10px;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text);
  font-family: var(--font-sans);
  font-size: 12.5px;
  text-align: left;
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-standard);
}

.ctx-item:hover {
  background-color: var(--bg-control-hover);
}

.ctx-item-viewer {
  color: var(--accent-light);
}

.ctx-item-config {
  color: var(--level-success);
}

.ctx-label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ctx-sep {
  height: 1px;
  background-color: var(--divider);
  margin: 3px 6px;
}
</style>
