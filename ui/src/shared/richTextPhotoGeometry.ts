export interface PhotoBounds { width: number; height: number }
export interface PhotoSelection extends PhotoBounds { x: number; y: number }
export type PhotoCorner = readonly [horizontal: -1 | 1, vertical: -1 | 1]

const clamp = (value: number, max: number, min = 0) => Math.max(min, Math.min(max, value))

export function initialPhotoSelection(bounds: PhotoBounds, ratio: number): PhotoSelection {
  const { width, height } = bounds
  const w = ratio ? Math.min(width, height * ratio) : Math.max(1, width * .82)
  const h = ratio ? Math.min(height, width / ratio) : Math.max(1, height * .82)
  return { x: (width - w) / 2, y: (height - h) / 2, width: w, height: h }
}

export function movePhotoSelection(
  selection: PhotoSelection, bounds: PhotoBounds, dx: number, dy: number,
): PhotoSelection {
  return {
    ...selection,
    x: clamp(selection.x + dx, bounds.width - selection.width),
    y: clamp(selection.y + dy, bounds.height - selection.height),
  }
}

export function resizePhotoSelection(
  selection: PhotoSelection, bounds: PhotoBounds, ratio: number, [sx, sy]: PhotoCorner, dx: number, dy: number,
): PhotoSelection {
  const anchorX = selection.x + (sx < 0 ? selection.width : 0)
  const anchorY = selection.y + (sy < 0 ? selection.height : 0)
  const maxWidth = sx > 0 ? bounds.width - anchorX : anchorX
  const maxHeight = sy > 0 ? bounds.height - anchorY : anchorY
  const w = selection.width + dx * sx
  const h = selection.height + dy * sy
  // Keep the opposite corner fixed. On a locked ratio the dominant drag axis
  // determines the size, but both image edges still constrain the result.
  const maxH = ratio ? Math.min(maxHeight, maxWidth / ratio) : maxHeight
  const height = ratio
    ? clamp(Math.abs(dx) >= Math.abs(dy) ? w / ratio : h, maxH, Math.min(maxH, Math.max(1, 1 / ratio)))
    : clamp(h, maxH, Math.min(1, maxH))
  const width = ratio ? height * ratio : clamp(w, maxWidth, Math.min(1, maxWidth))
  return { x: anchorX - (sx < 0 ? width : 0), y: anchorY - (sy < 0 ? height : 0), width, height }
}

export function outputPhotoSize(selection: PhotoSelection): PhotoBounds {
  return { width: Math.max(1, Math.round(selection.width)), height: Math.max(1, Math.round(selection.height)) }
}

// Browser encoding needs a second RGBA bitmap. Keep that allocation within
// 64 MiB; the original file can still be attached at its full dimensions.
export function canEncodePhotoSelection(selection: PhotoSelection): boolean {
  const { width, height } = outputPhotoSize(selection)
  return width * height <= 16_777_216
}
