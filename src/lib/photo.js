export async function compressPhoto(file) {
  if (!file.type.startsWith('image/')) {
    throw new Error('Можно отправить только фотографию.')
  }
  let bitmap
  try {
    bitmap = await createImageBitmap(file)
  } catch {
    throw new Error('Это фото не получилось открыть.')
  }
  try {
    const maxSide = 1600
    const scale = Math.min(1, maxSide / Math.max(bitmap.width, bitmap.height))
    const canvas = document.createElement('canvas')
    canvas.width = Math.max(1, Math.round(bitmap.width * scale))
    canvas.height = Math.max(1, Math.round(bitmap.height * scale))
    canvas.getContext('2d').drawImage(bitmap, 0, 0, canvas.width, canvas.height)
    let quality = 0.82
    let blob = await canvasToJpeg(canvas, quality)
    while (blob && blob.size > 900_000 && quality > 0.5) {
      quality -= 0.12
      blob = await canvasToJpeg(canvas, quality)
    }
    if (!blob || blob.size > 900_000) {
      throw new Error('Фотография слишком большая.')
    }
    return blob
  } finally {
    bitmap.close?.()
  }
}

function canvasToJpeg(canvas, quality) {
  return new Promise((resolve) => canvas.toBlob(resolve, 'image/jpeg', quality))
}
