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

export interface PrepareRestoreResult {
  zip_path: string
  ready_files: string[]
  mismatched_mods: MismatchedMod[]
  skipped_mods: SkippedMod[]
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
