// Block boundaries separate words, but are not typed characters. Count visible
// graphemes so a combining accent or a joined emoji counts as one character.
const Segmenter = Intl.Segmenter
const graphemes = Segmenter && new Segmenter(undefined, { granularity: 'grapheme' })
const words = Segmenter && new Segmenter(undefined, { granularity: 'word' })

export function richTextCount(blocks: string[]) {
  let characters = 0
  let wordCount = 0
  for (const block of blocks) {
    if (words && graphemes) {
      for (const entry of words.segment(block)) if (entry.isWordLike) wordCount++
      for (const entry of graphemes.segment(block)) if (entry.segment !== '\n') characters++
    } else {
      // Older browsers still edit and save; counts approximate Unicode words and code points.
      wordCount += block.match(/[\p{L}\p{N}][\p{L}\p{N}\p{M}'’]*/gu)?.length ?? 0
      for (const character of block) if (character !== '\n') characters++
    }
  }
  return { words: wordCount, characters }
}
