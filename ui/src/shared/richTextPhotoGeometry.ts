export function photoCropBox(width: number, height: number, maxWidth: number, maxHeight: number, offset: number) {
  const aspect = maxWidth / maxHeight
  const cropWidth = Math.min(width, height * aspect)
  const cropHeight = Math.min(height, width / aspect)
  const scale = Math.min(1, maxWidth / cropWidth, maxHeight / cropHeight)
  const position = Math.max(0, Math.min(1, offset))
  return {
    x: (width - cropWidth) * position,
    y: (height - cropHeight) * position,
    cropWidth,
    cropHeight,
    width: Math.max(1, Math.round(cropWidth * scale)),
    height: Math.max(1, Math.round(cropHeight * scale)),
  }
}
