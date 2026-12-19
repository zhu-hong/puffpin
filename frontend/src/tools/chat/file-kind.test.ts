import { describe, expect, it } from 'vitest'
import { fileExtensionTag, fileKind, filePreviewKind } from './file-kind'

describe('fileKind', () => {
	it('按扩展名判断常见文件类型', () => {
		expect(fileKind('report.pdf', '')).toBe('pdf')
		expect(fileKind('photo.JPG', '')).toBe('image')
		expect(fileKind('archive.tar.gz', '')).toBe('archive')
		expect(fileKind('notes.md', '')).toBe('doc')
		expect(fileKind('doc.docx', '')).toBe('doc')
		expect(fileKind('unknown.bin', '')).toBe('other')
		expect(fileKind('noext', '')).toBe('other')
	})
	it('扩展名无法判断时用 MIME 兜底', () => {
		expect(fileKind('noext', 'image/png')).toBe('image')
		expect(fileKind('noext', 'application/pdf')).toBe('pdf')
	})
	it('页面文件和文档扩展名', () => {
		expect(fileKind('slides.pages', '')).toBe('doc')
		expect(fileKind('表格.xlsx', '')).toBe('doc')
		expect(fileKind('plan.KEY', '')).toBe('doc')
	})
})

describe('fileExtensionTag', () => {
	it('取最后一个扩展名并转大写', () => {
		expect(fileExtensionTag('report.pdf')).toBe('PDF')
		expect(fileExtensionTag('archive.tar.gz')).toBe('GZ')
		expect(fileExtensionTag('photo.JPG')).toBe('JPG')
	})
	it('无扩展名、点开头和超长扩展名显示 FILE', () => {
		expect(fileExtensionTag('README')).toBe('FILE')
		expect(fileExtensionTag('.env')).toBe('FILE')
		expect(fileExtensionTag('slides.pages')).toBe('FILE')
		expect(fileExtensionTag('trailing.')).toBe('FILE')
	})
})

describe('filePreviewKind', () => {
	it('按扩展名识别五类预览，大小写无关', () => {
		expect(filePreviewKind('photo.PNG')).toBe('image')
		expect(filePreviewKind('scan.heic')).toBe('image')
		expect(filePreviewKind('contract.PDF')).toBe('pdf')
		expect(filePreviewKind('notes.MD')).toBe('text')
		expect(filePreviewKind('src/app.tsx')).toBe('text')
		expect(filePreviewKind('voice.m4a')).toBe('audio')
		expect(filePreviewKind('clip.webm')).toBe('video')
	})
	it('只按扩展名判断，不让 MIME 参与', () => {
		expect(fileKind('noext', 'image/png')).toBe('image')
		expect(filePreviewKind('noext')).toBeNull()
		expect(fileKind('blob', 'application/pdf')).toBe('pdf')
		expect(filePreviewKind('blob')).toBeNull()
	})
	it('Office、压缩包和未知扩展名不进入预览', () => {
		expect(filePreviewKind('report.docx')).toBeNull()
		expect(filePreviewKind('archive.zip')).toBeNull()
		expect(filePreviewKind('unknown.bin')).toBeNull()
		expect(filePreviewKind('README')).toBeNull()
	})
	it('文本白名单覆盖设计里的纯文本和常见源码', () => {
		const extensions = [
			'txt',
			'md',
			'csv',
			'json',
			'jsonl',
			'log',
			'yaml',
			'yml',
			'xml',
			'ini',
			'toml',
			'conf',
			'js',
			'mjs',
			'cjs',
			'jsx',
			'ts',
			'mts',
			'cts',
			'tsx',
			'css',
			'scss',
			'html',
			'htm',
			'go',
			'py',
			'rb',
			'java',
			'kt',
			'c',
			'h',
			'cc',
			'cpp',
			'hpp',
			'cs',
			'rs',
			'swift',
			'php',
			'lua',
			'sh',
			'bash',
			'zsh',
			'ps1',
			'sql',
		]
		for (const extension of extensions) {
			expect(filePreviewKind(`file.${extension}`)).toBe('text')
		}
	})
})
