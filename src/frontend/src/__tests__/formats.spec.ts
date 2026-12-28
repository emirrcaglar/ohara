import { describe, expect, it } from 'vitest'
import { getMediaFormat } from '../types/api'
import { isSupportedUploadName } from '../utils/uploadFiles'

describe('multi-format media helpers', () => {
  it('resolves format from explicit format, extension, or filename', () => {
    expect(getMediaFormat({ format: 'epub' })).toBe('epub')
    expect(getMediaFormat({ format: 'pdf' })).toBe('pdf')
    expect(getMediaFormat({ fileExtension: '.EPUB' })).toBe('epub')
    expect(getMediaFormat({ fileExtension: '.pdf' })).toBe('pdf')
    expect(getMediaFormat({ fileName: 'Dune.epub' })).toBe('epub')
    expect(getMediaFormat({ fileName: 'Spec.PDF' })).toBe('pdf')
    expect(getMediaFormat({ fileName: 'One Piece Ch. 001.cbz' })).toBe('cbz')
    expect(getMediaFormat({})).toBe('cbz')
  })

  it('accepts cbz, epub, and pdf upload filenames case-insensitively', () => {
    expect(isSupportedUploadName('chapter.cbz')).toBe(true)
    expect(isSupportedUploadName('BOOK.EPUB')).toBe(true)
    expect(isSupportedUploadName('manual.pdf')).toBe(true)
    expect(isSupportedUploadName('notes.txt')).toBe(false)
    expect(isSupportedUploadName('archive.zip')).toBe(false)
  })
})
