import type {
  AppInfo,
  AppSettings,
  BackupOptions,
  BackupProgress,
  BackupResult,
  ConfigFileEntry,
  ConfigTextContent,
  CrossVersionExecuteRequest,
  CrossVersionExecuteResult,
  CrossVersionPrepareResult,
  LogEntry,
  PrepareRestoreResult,
  RestoreResult,
  ScanResult,
  VersionAssets,
} from '../types'

export const isWailsAvailable = (): boolean => {
  return (
    typeof window !== 'undefined' &&
    typeof window.runtime !== 'undefined' &&
    typeof window.go?.main?.App !== 'undefined'
  )
}

function appApi() {
  return window.go?.main?.App
}

export function onWailsEvent<T = any>(eventName: string, handler: (payload: T) => void): () => void {
  if (typeof window !== 'undefined' && window.runtime?.EventsOn) {
    return window.runtime.EventsOn(eventName, (data: T) => handler(data))
  }
  return () => {}
}

export function subscribeToLogs(handler: (entry: LogEntry) => void): () => void {
  return onWailsEvent<LogEntry>('log:new', handler)
}

export function subscribeToBackupProgress(handler: (progress: BackupProgress) => void): () => void {
  return onWailsEvent<BackupProgress>('backup:progress', handler)
}

export async function getAppInfo(): Promise<AppInfo> {
  if (appApi()?.GetAppInfo) {
    return await appApi()!.GetAppInfo()
  }
  return {
    name: 'Minecraft 个人配置备份工具',
    version: '2.0.0-dev',
    description: 'Minecraft 模组与配置文件备份还原工具',
    os: 'windows',
    arch: 'amd64',
  }
}

export async function getSettings(): Promise<AppSettings> {
  if (appApi()?.GetSettings) {
    return await appApi()!.GetSettings()
  }
  return {
    mc_dir: 'C:\\Users\\Demo\\AppData\\Roaming\\.minecraft',
    backup_dir: 'D:\\MCBackups',
    backup_cache: true,
    backup_resourcepacks: false,
    backup_shaderpacks: false,
    backup_schematics: false,
    cpu_ultra: true,
  }
}

export async function saveSettings(cfg: AppSettings): Promise<void> {
  if (appApi()?.SaveSettings) {
    await appApi()!.SaveSettings(cfg)
  }
}

export async function getLogs(): Promise<LogEntry[]> {
  if (appApi()?.GetLogs) {
    return (await appApi()!.GetLogs()) || []
  }
  return []
}

export async function clearLogs(): Promise<void> {
  if (appApi()?.ClearLogs) {
    await appApi()!.ClearLogs()
  }
}

export async function selectFolder(title: string): Promise<string> {
  if (appApi()?.SelectFolder) {
    return (await appApi()!.SelectFolder(title)) || ''
  }
  return ''
}

export async function openPathInExplorer(targetPath: string): Promise<void> {
  if (appApi()?.OpenPathInExplorer) {
    await appApi()!.OpenPathInExplorer(targetPath)
  }
}

export async function scanVersions(mcPath: string): Promise<string[]> {
  if (appApi()?.ScanVersions) {
    return (await appApi()!.ScanVersions(mcPath)) || []
  }
  return ['1.21.1-Fabric', '1.20.1-Forge']
}

export async function scanModsAndConfigs(mcPath: string, selectedVersion: string): Promise<ScanResult> {
  if (appApi()?.ScanModsAndConfigs) {
    return await appApi()!.ScanModsAndConfigs(mcPath, selectedVersion)
  }
  return {
    config_dir: `${mcPath}\\versions\\${selectedVersion}\\config`,
    mods_dir: `${mcPath}\\versions\\${selectedVersion}\\mods`,
    mods: [
      {
        id: 'sodium',
        name: 'Sodium',
        version: '0.6.0',
        jar_name: 'sodium-fabric-0.6.0.jar',
        jar_path: `${mcPath}\\mods\\sodium-fabric-0.6.0.jar`,
        configs: ['sodium-options.json'],
        config_dir: `${mcPath}\\config`,
        icon: '',
      },
      {
        id: 'litematica',
        name: 'Litematica',
        version: '0.19.50',
        jar_name: 'litematica-fabric-0.19.50.jar',
        jar_path: `${mcPath}\\mods\\litematica-fabric-0.19.50.jar`,
        configs: ['litematica.json', '../schematics'],
        config_dir: `${mcPath}\\config`,
        icon: '',
      },
    ],
  }
}

export async function scanVersionAssets(mcPath: string, selectedVersion: string): Promise<VersionAssets> {
  if (appApi()?.ScanVersionAssets) {
    return await appApi()!.ScanVersionAssets(mcPath, selectedVersion)
  }
  return {
    resource_packs: { source_dir: '', target_dir: '', shared_dir: false, items: [] },
    shader_packs: { source_dir: '', target_dir: '', shared_dir: false, items: [] },
    schematics: { source_dir: '', target_dir: '', shared_dir: false, items: [] },
    has_resourcepack_order: false,
  }
}

export async function locateModFile(jarPath: string): Promise<void> {
  if (appApi()?.LocateModFile) {
    await appApi()!.LocateModFile(jarPath)
  }
}

export async function openModConfig(configDir: string, configRelPath: string): Promise<void> {
  if (appApi()?.OpenModConfig) {
    await appApi()!.OpenModConfig(configDir, configRelPath)
  }
}

export async function listConfigFiles(configDir: string, configRelPaths: string[]): Promise<ConfigFileEntry[]> {
  if (appApi()?.ListConfigFiles) {
    return (await appApi()!.ListConfigFiles(configDir, configRelPaths)) || []
  }
  return configRelPaths.map((rel) => ({
    name: rel.split('/').pop() || rel,
    rel_path: rel.replace(/^(\.\.\/)+/, ''),
    full_path: `${configDir}\\${rel}`,
    size: 512,
    ext: '.json',
    is_text: true,
  }))
}

export async function readConfigTextFile(fullPath: string): Promise<ConfigTextContent> {
  if (appApi()?.ReadConfigTextFile) {
    return await appApi()!.ReadConfigTextFile(fullPath)
  }
  const demo = JSON.stringify({ quality: 'fancy', graphics: { clouds: true, renderDistance: 16 } }, null, 2)
  return {
    full_path: fullPath,
    name: fullPath.split(/[\\/]/).pop() || 'config.json',
    ext: '.json',
    size: demo.length,
    content: demo,
    line_count: demo.split('\n').length,
    truncated: false,
    is_binary: false,
  }
}

export async function executeBackup(
  mcPath: string,
  selectedVersion: string,
  selectedIDs: string[],
  backupDir: string,
  opts: BackupOptions
): Promise<BackupResult> {
  if (appApi()?.ExecuteBackup) {
    return await appApi()!.ExecuteBackup(mcPath, selectedVersion, selectedIDs, backupDir, opts)
  }
  throw new Error('Wails runtime unavailable')
}

export async function cancelBackup(): Promise<void> {
  if (appApi()?.CancelBackup) {
    await appApi()!.CancelBackup()
  }
}

export async function prepareRestore(mcPath: string, selectedVersion: string): Promise<PrepareRestoreResult | null> {
  if (appApi()?.PrepareRestore) {
    return await appApi()!.PrepareRestore(mcPath, selectedVersion)
  }
  return null
}

export async function commitRestore(
  mcPath: string,
  selectedVersion: string,
  zipPath: string,
  approvedFiles: string[]
): Promise<RestoreResult> {
  if (appApi()?.CommitRestore) {
    return await appApi()!.CommitRestore(mcPath, selectedVersion, zipPath, approvedFiles)
  }
  throw new Error('Wails runtime unavailable')
}

export async function prepareCrossVersionMigrate(
  mcPath: string,
  sourceVersion: string,
  targetVersion: string
): Promise<CrossVersionPrepareResult> {
  if (appApi()?.PrepareCrossVersionMigrate) {
    return await appApi()!.PrepareCrossVersionMigrate(mcPath, sourceVersion, targetVersion)
  }
  throw new Error('Wails runtime unavailable')
}

export async function executeCrossVersionMigrate(
  mcPath: string,
  req: CrossVersionExecuteRequest
): Promise<CrossVersionExecuteResult> {
  if (appApi()?.ExecuteCrossVersionMigrate) {
    return await appApi()!.ExecuteCrossVersionMigrate(mcPath, req)
  }
  throw new Error('Wails runtime unavailable')
}
