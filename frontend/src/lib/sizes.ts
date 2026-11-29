export const ASPECT_RATIOS = ['1:1', '3:4', '4:3', '16:9', '9:16'] as const
export const RESOLUTIONS = ['1K', '2K', '4K'] as const

export type AspectRatio = (typeof ASPECT_RATIOS)[number]
export type Resolution = (typeof RESOLUTIONS)[number]

const SIZES: Record<AspectRatio, Record<Resolution, string>> = {
  '1:1': { '1K': '1024×1024', '2K': '2048×2048', '4K': '4096×4096' },
  '3:4': { '1K': '1024×1536', '2K': '1536×2048', '4K': '3072×4096' },
  '4:3': { '1K': '1536×1024', '2K': '2048×1536', '4K': '4096×3072' },
  '16:9': { '1K': '1536×864', '2K': '2048×1152', '4K': '4096×2304' },
  '9:16': { '1K': '864×1536', '2K': '1152×2048', '4K': '2304×4096' },
}

export function sizeFor(ratio: string, resolution: string) {
  const matchedRatio = (ASPECT_RATIOS as readonly string[]).includes(ratio) ? (ratio as AspectRatio) : '1:1'
  const matchedResolution = (RESOLUTIONS as readonly string[]).includes(resolution) ? (resolution as Resolution) : '1K'
  return SIZES[matchedRatio][matchedResolution]
}

export function ratioFromSize(size: string): AspectRatio {
  for (const ratio of ASPECT_RATIOS) {
    for (const resolution of RESOLUTIONS) {
      if (SIZES[ratio][resolution] === size) return ratio
    }
  }
  return '1:1'
}

export function resolutionFromSize(size: string): Resolution {
  for (const ratio of ASPECT_RATIOS) {
    for (const resolution of RESOLUTIONS) {
      if (SIZES[ratio][resolution] === size) return resolution
    }
  }
  return '1K'
}
