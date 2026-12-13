export type LogLevel = 'info' | 'success' | 'warning' | 'error'

export interface AppInfo {
  name: string
  version: string
  description: string
  os: string
  arch: string
}

export interface AppSettings {
  mc_dir: string
  backup_dir: string
  backup_cache: boolean
  backup_resourcepacks: boolean
  backup_shaderpacks: boolean
  backup_schematics: boolean
  cpu_ultra: boolean
}

export interface BackupOptions {
  backup_cache: boolean
  backup_resourcepacks: boolean
  backup_shaderpacks: boolean
  backup_schematics: boolean
  selected_resourcepacks?: string[]
  selected_shaderpacks?: string[]
  selected_schematics?: string[]
  cpu_ultra: boolean
}

export interface LogEntry {
  id: number
  timestamp: string
  level: LogLevel
  category?: string
  target?: string
  message: string
}

export interface ModInfo {
  id: string
  name: string
  version: string
  jar_name: string
  jar_path: string
  configs: string[]
  config_dir: string
  icon: string
  selected?: boolean
}

export interface ScanResult {
  mods: ModInfo[]
  config_dir: string
  mods_dir: string
}

export interface BackupProgress {
  current: number
  total: number
  filename: string
}

export interface BackupResult {
  zip_name: string
  zip_path: string
  files_count: number
  total_bytes: number
  message: string
}

export interface MismatchedMod {
  mod_id: string
  mod_name: string
  backup_ver: string
  target_ver: string
  src_rel: string
}

export interface SkippedMod {
  mod_id: string
  mod_name: string
}

export interface RestoreExtraItem {
  label: string
  src_rel: string
  family?: string
}

export interface PrepareRestoreResult {
  zip_path: string
  ready_files: string[]
  mismatched_mods: MismatchedMod[]
  skipped_mods: SkippedMod[]
  map_caches: RestoreExtraItem[]
  resource_packs: RestoreExtraItem[]
  has_resourcepack_order: boolean
  shader_packs: RestoreExtraItem[]
  schematics: RestoreExtraItem[]
  legacy: boolean
}

export interface RestoreResult {
  restored_count: number
  message: string
}

export interface ConfigFileEntry {
  name: string
  rel_path: string
  full_path: string
  size: number
  ext: string
  is_text: boolean
}

export interface ConfigTextContent {
  full_path: string
  name: string
  ext: string
  size: number
  content: string
  line_count: number
  truncated: boolean
  is_binary: boolean
}

export interface MigrateConfigItem {
  archive_rel: string
  source_full_path: string
  is_dir: boolean
  is_cache: boolean
  risk_level: 'safe' | 'warn' | 'cache'
  risk_note?: string
  mod_ids: string[]
  mod_names: string[]
  source_ver: string
  target_ver: string
  same_version: boolean
  default_checked: boolean
}

export interface KeybindsSummary {
  available: boolean
  compatible: boolean
  source_count: number
  diff_count: number
  source_data_ver: number
  target_data_ver: number
  note: string
}

export interface MapCacheItem {
  family: 'xaero' | 'voxy' | 'distant_horizons'
  family_label: string
  folder_name: string
  archive_rel: string
  full_path: string
  file_count: number
  size: number
  isolated: boolean
  exists_in_target: boolean
  shared_dir: boolean
}

export interface PackItem {
  name: string
  display_name?: string
  description?: string
  pack_format?: number
  mc_version?: string
  icon?: string
  features?: string[]
  archive_rel?: string
  full_path?: string
  is_dir: boolean
  is_config?: boolean
  companion_config_name?: string
  companion_config_path?: string
  size: number
  exists_in_target: boolean
  selected?: boolean
}

export interface VersionAssets {
  resource_packs: PackGroup
  shader_packs: PackGroup
  schematics: PackGroup
  has_resourcepack_order: boolean
}

export interface PackGroup {
  source_dir: string
  target_dir: string
  shared_dir: boolean
  items: PackItem[]
}

export interface CrossVersionPrepareResult {
  source_version: string
  target_version: string
  target_isolated: boolean
  common_mod_count: number
  source_only_count: number
  target_only_count: number
  config_items: MigrateConfigItem[]
  keybinds: KeybindsSummary
  map_caches: MapCacheItem[]
  resource_packs: PackGroup
  has_resourcepack_order: boolean
  shader_packs: PackGroup
  schematics: PackGroup
}

export interface CrossVersionExecuteRequest {
  source_version: string
  target_version: string
  archive_rels: string[]
  map_caches: string[]
  sync_keybinds: boolean
  sync_resourcepack_order: boolean
  resource_packs: string[]
  shader_packs: string[]
  schematics: string[]
  backup_dir: string
  create_rollback: boolean
}

export interface CrossVersionExecuteResult {
  configs_copied: number
  map_caches_copied: number
  keybinds_merged: number
  resource_packs_copied: number
  resourcepack_order_synced: boolean
  shader_packs_copied: number
  schematics_copied: number
  rollback_zip?: string
  message: string
}
