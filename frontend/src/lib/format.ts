import { t } from '../i18n'
import { GPUInfo, HostReport, Locale, VMDetail } from '../types'

// Human-readable values for the main view (docs/ui-redesign.md §4.3).
// Raw values stay available under "Technical details".

const MEMORY_CHOICES = [4, 6, 8, 12, 16, 24, 32, 48, 64]

/**
 * Largest offered memory size that fits in 60% of physical RAM and in the
 * commit memory free now, minus 1 GB for QEMU and 2 GB for the host. Mirrors
 * host.RecommendedMemoryGB (internal/host/memory.go).
 */
export function recommendedMemoryGB(host: HostReport): number {
  let limit = host.total_ram_gb * 0.6
  if (host.commit_avail_gb > 0) limit = Math.min(limit, host.commit_avail_gb - 3)
  return MEMORY_CHOICES.reduce((best, m) => (m <= limit ? m : best), MEMORY_CHOICES[0])
}

/** "16G" / "16384M" / "16GiB" → "16 GB". Unknown shapes pass through. */
export function formatMemory(raw: string): string {
  const m = /^\s*(\d+(?:\.\d+)?)\s*([KMGT])?(?:i?B)?\s*$/i.exec(raw ?? '')
  if (!m) return raw
  const n = Number(m[1])
  const unit = (m[2] ?? 'M').toUpperCase()
  const gb = unit === 'T' ? n * 1024 : unit === 'G' ? n : unit === 'M' ? n / 1024 : n / 1024 / 1024
  const rounded = gb >= 10 ? Math.round(gb) : Math.round(gb * 10) / 10
  return `${rounded} GB`
}

export function controllerLabel(raw: string): string {
  switch ((raw ?? '').toLowerCase()) {
    case 'ahci': case 'sata': return 'SATA'
    case 'nvme': return 'NVMe'
    case 'virtio': return 'VirtIO'
    default: return raw ? raw.toUpperCase() : '—'
  }
}

function findGPU(host: HostReport, icd: string): GPUInfo | undefined {
  const norm = (s: string) => s.replace(/\//g, '\\').toLowerCase()
  return (host.gpus ?? []).find((g) => norm(g.vulkan_icd) === norm(icd))
}

/** Drop vendor boilerplate: "NVIDIA GeForce RTX 4070 Ti" → "RTX 4070 Ti". */
export function shortGPUName(name: string): string {
  return name
    .replace(/^NVIDIA\s+(GeForce\s+)?/i, '')
    .replace(/^AMD\s+(Radeon\s+)?(?=RX|Pro)/i, 'Radeon ')
    .replace(/^Intel\(R\)\s+/i, 'Intel ')
    .trim()
}

/** "1920x1080" → "1080p"; non-16:9 sizes keep "W×H". */
export function resolutionLabel(raw: string): string {
  const m = /^(\d+)\s*[x×]\s*(\d+)$/i.exec(raw ?? '')
  if (!m) return raw
  const w = Number(m[1]), h = Number(m[2])
  return Math.abs(w / h - 16 / 9) < 0.01 ? `${h}p` : `${w}×${h}`
}

/** A `gpu` value ("auto" or a Vulkan ICD path) as the card's short name, e.g. "RTX 4070 Ti". */
export function gpuLabel(locale: Locale, icd: string | undefined, host: HostReport): string {
  if (!icd || icd === 'auto') {
    return host.recommended_gpu ? shortGPUName(host.recommended_gpu.name) : t(locale, 'gpuAuto')
  }
  const found = findGPU(host, icd)
  return found ? shortGPUName(found.name) : t(locale, 'gpuAuto')
}

export function graphicsLabel(locale: Locale, d: VMDetail, host: HostReport): string {
  if (d.graphics && d.graphics !== 'reims-vgpu') return t(locale, 'softwareGraphics')
  const gpu = gpuLabel(locale, d.gpu, host)
  const res = resolutionLabel(d.resolution)
  const screens = d.displays > 1 ? `${d.displays} × ${res}` : res
  return res ? `${gpu} · ${screens}` : gpu
}

export function sshCommand(port: number): string {
  return `ssh -p ${port} 127.0.0.1`
}
