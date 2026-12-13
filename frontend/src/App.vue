<script setup lang="ts">
import { ref, onMounted, onUnmounted } from 'vue'
import TopBar from './components/TopBar.vue'
import LogDrawer from './components/LogDrawer.vue'
import SettingsModal from './components/SettingsModal.vue'
import WorkbenchView from './views/WorkbenchView.vue'
import type { AppInfo, AppSettings, LogEntry } from './types'
import {
  clearLogs,
  getAppInfo,
  getLogs,
  getSettings,
  onWailsEvent,
  saveSettings,
  subscribeToLogs,
} from './utils/wails'

const appInfo = ref<AppInfo>({
  name: 'Minecraft 个人配置备份工具',
  version: '2.0.0',
  description: 'Minecraft 模组与配置文件备份还原工具',
  os: 'windows',
  arch: 'amd64',
})

const appSettings = ref<AppSettings>({
  mc_dir: '',
  backup_dir: '',
  backup_cache: true,
  backup_resourcepacks: false,
  backup_shaderpacks: false,
  backup_schematics: false,
  cpu_ultra: true,
})

const logs = ref<LogEntry[]>([])
const showSettingsModal = ref(false)
const selectedVersion = ref('')
const modCount = ref(0)
const systemNotice = ref('')

let unsubscribeLogs: (() => void) | null = null
let unsubscribeSecondInstance: (() => void) | null = null
let noticeTimer: number | null = null

const showSystemNotice = (message: string) => {
  systemNotice.value = message
  if (noticeTimer !== null) window.clearTimeout(noticeTimer)
  noticeTimer = window.setTimeout(() => {
    if (systemNotice.value === message) systemNotice.value = ''
    noticeTimer = null
  }, 3200)
}

const handleSaveSettings = async (cfg: AppSettings) => {
  appSettings.value = { ...cfg }
  try {
    await saveSettings(cfg)
  } catch (e: any) {
    showSystemNotice(`保存设置失败: ${e?.message || e}`)
  }
}

const handleClearLogs = async () => {
  await clearLogs()
  logs.value = []
}

onMounted(async () => {
  unsubscribeLogs = subscribeToLogs((entry) => {
    if (!entry) return
    logs.value.push({ ...entry, id: entry.id || Date.now() + Math.random() })
    if (logs.value.length > 500) {
      logs.value.shift()
    }
  })

  unsubscribeSecondInstance = onWailsEvent('app:second-instance', () => {
    showSystemNotice('程序已在运行，已激活当前窗口')
  })

  try {
    const [info, cfg, initialLogs] = await Promise.all([getAppInfo(), getSettings(), getLogs()])
    appInfo.value = info
    appSettings.value = cfg
    logs.value = initialLogs
  } catch (e: any) {
    showSystemNotice(`初始化失败: ${e?.message || e}`)
  }
})

onUnmounted(() => {
  unsubscribeLogs?.()
  unsubscribeSecondInstance?.()
  if (noticeTimer !== null) window.clearTimeout(noticeTimer)
})
</script>

<template>
  <div class="app-layout">
    <TopBar
      :version="appInfo.version"
      :selected-version="selectedVersion"
      :mod-count="modCount"
      @open-settings="showSettingsModal = true"
    />

    <SettingsModal
      :visible="showSettingsModal"
      :settings="appSettings"
      @close="showSettingsModal = false"
      @save="handleSaveSettings"
    />

    <transition name="fade">
      <div v-if="systemNotice" class="system-notice" role="status" aria-live="polite">
        {{ systemNotice }}
      </div>
    </transition>

    <main class="main-content">
      <WorkbenchView
        :settings="appSettings"
        @update-settings="handleSaveSettings"
        @open-settings="showSettingsModal = true"
        @version-change="(v) => (selectedVersion = v)"
        @mods-count-change="(c) => (modCount = c)"
      />
    </main>

    <LogDrawer :logs="logs" @clear="handleClearLogs" />
  </div>
</template>

<style scoped>
.app-layout {
  position: relative;
  display: flex;
  flex-direction: column;
  width: 100vw;
  height: 100vh;
  background-color: var(--bg-app);
  overflow: hidden;
}

.system-notice {
  position: fixed;
  top: 56px;
  left: 50%;
  transform: translateX(-50%);
  z-index: 1200;
  padding: 8px 16px;
  border-radius: 6px;
  background-color: var(--bg-surface-alt);
  border: 1px solid var(--tone-info-stroke);
  color: var(--color-text);
  font-size: 13px;
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.36);
  pointer-events: none;
}

.main-content {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  padding: 12px 16px 0;
  background-color: var(--bg-app);
}

.fade-enter-active,
.fade-leave-active {
  transition: opacity var(--duration-fast) var(--ease-standard);
}

.fade-enter-from,
.fade-leave-to {
  opacity: 0;
}
</style>
