export type Locale = 'zh-CN' | 'en-US'

export interface Config {
  data_root: string
  locale: Locale
  active_runtime?: string
  auto_pin_pcores: boolean
  default_gpu?: string
  runtime_channel?: 'stable' | 'candidate' | ''
  minimize_to_tray?: boolean
}

export interface DisplayInfo {
  name?: string
  width: number
  height: number
  scale_pct: number
  refresh_hz?: number
  primary: boolean
}

export interface DisplayPreset {
  resolution: string
  label: string
  hidpi: boolean
  recommended?: boolean
}

/** One frame of a VM's screen (thumbnail_flow.go). Empty data_url: none yet. */
export interface VMThumbnail {
  data_url: string
  captured_at: number
  live: boolean
}

export interface VMStats {
  name: string
  running: boolean
  pid?: number
  cpu_percent: number
  memory_rss_bytes: number
  memory_private_bytes: number
  disk_actual_bytes: number
  disk_virtual_bytes: number
  disk_format?: string
  uptime_seconds: number
  guest_tools_connected: boolean
  guest_tools_mount_mode?: string
  guest_tools_sleep_guard: boolean
}

export interface AudioInfo {
  output_count: number
  input_count: number
  output_devices?: string[]
  input_devices?: string[]
  default_backend?: string
}

export interface DiskResizeResult {
  path: string
  old_virtual_bytes: number
  new_virtual_bytes: number
  guest_expand_cmd: string
}

export interface DiskCompactResult {
  path: string
  before_bytes: number
  after_bytes: number
  reclaimed_bytes: number
}

export interface GPUInfo {
  name: string
  vulkan_icd: string
  kind: 'discrete' | 'integrated' | 'virtual' | 'unknown'
}

export interface WHPXCapabilities {
  modern_os: boolean
  apic_emulation: boolean
  kernel_irqchip_available: boolean
  nested_virt_property: boolean
  nested_virt_probe_error?: string
}

export type OptimizationStatus = 'recommended' | 'available' | 'experimental' | 'auto' | 'unavailable'

export interface Optimization {
  id: 'pcore_pin' | 'kernel_irqchip' | 'cold_reboot' | 'discrete_gpu' | string
  status: OptimizationStatus
  supported: boolean
  recommended: boolean
  detail?: string
}

export interface HostReport {
  os: string
  arch: string
  logical_cpus: number
  physical_cores: number
  has_hybrid_cores: boolean
  p_core_count: number
  e_core_count: number
  p_core_mask: number
  p_core_mask_hex: string
  p_core_logical_cpus?: number[]
  e_core_logical_cpus?: number[]
  lpe_core_count?: number
  non_lpe_mask?: number
  non_lpe_mask_hex?: string
  non_lpe_logical_cpus?: number[]
  total_ram_gb: number
  avail_ram_gb: number
  memory_load_pct?: number
  /** Windows commit memory: QEMU commits all guest RAM at start. */
  commit_avail_gb: number
  commit_limit_gb: number
  data_root: string
  data_root_drive_type?: string
  free_disk_gb: number
  whpx: 'ready' | 'no_hypervisor' | 'missing' | 'unsupported'
  whpx_caps?: WHPXCapabilities
  needs_cold_reboot_workaround?: boolean
  gpus: GPUInfo[]
  recommended_gpu?: GPUInfo
  displays?: DisplayInfo[]
  primary_display?: DisplayInfo
  recommended_resolution?: string
  display_presets?: DisplayPreset[]
  audio?: AudioInfo
}

export interface RuntimeManifest {
  commit: string
  full_commit: string
  qemu_version: string
  util_version: string
  built_at: string
  file_count: number
  dll_count: number
  raw_bytes: number
}

export interface InstalledRuntime {
  commit: string
  dir: string
  active: boolean
  manifest: RuntimeManifest
}

export interface VMListItem {
  name: string
  dir: string
  pid: number | null
  state: 'running' | 'stopped' | 'broken'
}

export interface PendingChange {
  field: string
  from: string
  to: string
}

export interface AppState {
  config: Config
  host: HostReport
  optimizations?: Optimization[]
  runtimes: InstalledRuntime[] | null
  active_runtime?: InstalledRuntime
  vms: VMListItem[] | null
  transitions: Record<string, string>
  pending_changes: Record<string, PendingChange[]>
  /** First launch: no data folder chosen yet (setup.go). */
  needs_setup: boolean
  app_version?: string
}

export interface AppUpdateInfo {
  current: string
  latest: string
  has_update: boolean
  page_url?: string
  download_url?: string
  asset_name?: string
  asset_size?: number
  published_at?: string
}

export interface VMDetail {
  name: string
  state: string
  kind: string
  directory: string
  cpus: number
  memory: string
  disk: string
  disk_controller: string
  graphics: string
  display: string
  displays: number
  resolution: string
  gpu: string
  has_opencore: boolean
  has_installer: boolean
  recovery_mode?: boolean
  installer_path?: string
  cpu_model: string
  audio: boolean
  audio_backend?: string
  audio_raw: string
  network: boolean
  network_summary: string
  ssh_port: number
  logs: boolean
  log_level: string
  stop_timeout: number
  capture: boolean
  borderless: boolean
  extra_args: string
  guest_tools_attached?: boolean
  guest_tools_configured?: boolean
  guest_tools_connected?: boolean
  guest_tools_mount_mode?: string
  guest_tools_prevent_sleep?: boolean
  guest_tools_sleep_active?: boolean
  guest_tools_agent_version?: number
  shared_dir?: string
  guest_lang?: string
}

export interface ValidationIssue {
  field: string
  code: string
  message: string
}

export interface CreateOpts {
  name: string
  dir?: string
  source_mode?: 'offline' | 'apple' | 'installer' | 'disk'
  /** With macos: an offline installer of that release (reims-ctl create --offline). */
  offline?: boolean
  macos?: string
  installer?: string
  cpus: number
  memory: string
  disk_size?: string
  disk?: string
  disk_mode?: 'copy' | 'in-place'
  disk_controller?: 'nvme' | 'ahci' | 'virtio'
  graphics: 'reims-vgpu' | 'vmware-svga'
  gpu: string
  resolution: string
  displays: number
  borderless?: boolean
  capture?: boolean
  audio?: boolean
  network?: boolean
  ssh_port?: number
  logs?: boolean
  guest_lang?: string
  start?: boolean
}

export interface SetOpts {
  name: string
  cpus?: number
  memory?: string
  graphics?: string
  displays?: number
  disk_controller?: string
  resolution?: string
  borderless?: boolean
  capture?: boolean
  gpu?: string
  logs?: boolean
  log_level?: string
  audio?: boolean
  audio_backend?: string
  network?: boolean
  ssh_port?: number
  stop_timeout?: number
  extra_args?: string
  guest_lang?: string
}

export interface LogEntry {
  ts: string
  source: string
  line: string
}

export type TaskStatus = 'running' | 'done' | 'failed' | 'canceled'

/** A tracked long-running job pushed as "reims:task" (tasks.go). */
export interface Task {
  id: string
  kind: 'installer-download' | 'vm-create' | string
  subject: string
  vm?: string
  step: string
  done: number
  total: number
  /** -1 when unknown */
  percent: number
  /** bytes per second, 0 when unknown */
  rate: number
  status: TaskStatus
  error?: string
  result?: string
  cancelable: boolean
  started_at: number
  updated_at: number
}

/** An offline installer Apple offers (`reims-util offline-installer list`). */
export interface Release {
  product: string
  title: string
  version: string
  build: string
  posted: string
  size: number
}

/** A file kept in the installers directory. */
export interface CachedInstaller {
  name: string
  path: string
  bytes: number
  kind: 'offline' | 'online' | 'ipsw' | 'other'
  partial: boolean
  title?: string
  version?: string
  build?: string
}

/** A published runtime (GitHub Release, internal/runtime/remote.go). */
export interface RemoteRuntime {
  commit: string
  tag: string
  channel: 'stable' | 'candidate'
  published_at: string
  page_url: string
  archive_name: string
  archive_url: string
  archive_size: number
  sums_url: string
  source_name?: string
  source_url?: string
}

export interface DataRootChoice {
  path: string
  free_gb: number
  system: boolean
  external: boolean
  recommended: boolean
}

export interface DataRootCheck {
  path: string
  free_gb: number
  system: boolean
  external: boolean
  has_config: boolean
  error?: string
}
