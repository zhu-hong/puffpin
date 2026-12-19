export type FileKind = 'pdf' | 'image' | 'archive' | 'doc' | 'other'
export type FilePreviewKind = 'image' | 'pdf' | 'text' | 'audio' | 'video'

const EXTENSION_KIND: Record<string, FileKind> = {
	pdf: 'pdf',
	png: 'image',
	jpg: 'image',
	jpeg: 'image',
	gif: 'image',
	webp: 'image',
	svg: 'image',
	heic: 'image',
	bmp: 'image',
	zip: 'archive',
	rar: 'archive',
	'7z': 'archive',
	tar: 'archive',
	gz: 'archive',
	doc: 'doc',
	docx: 'doc',
	txt: 'doc',
	md: 'doc',
	rtf: 'doc',
	pages: 'doc',
	xls: 'doc',
	xlsx: 'doc',
	csv: 'doc',
	ppt: 'doc',
	pptx: 'doc',
	key: 'doc',
	numbers: 'doc',
}

const TEXT_PREVIEW_EXTENSIONS = new Set([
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
])

const AUDIO_PREVIEW_EXTENSIONS = new Set(['mp3', 'wav', 'm4a', 'ogg'])
const VIDEO_PREVIEW_EXTENSIONS = new Set(['mp4', 'webm', 'mov'])

function fileExtension(name: string): string {
	const base = name.split(/[\\/]/).pop() ?? name
	const dot = base.lastIndexOf('.')
	if (dot <= 0 || dot === base.length - 1) {
		return ''
	}
	return base.slice(dot + 1)
}

export function fileExtensionTag(name: string): string {
	const extension = fileExtension(name)
	if (extension.length === 0 || extension.length > 4) {
		return 'FILE'
	}
	return extension.toUpperCase()
}

export function fileKind(name: string, mime: string): FileKind {
	const byExtension = EXTENSION_KIND[fileExtension(name).toLowerCase()]
	if (byExtension) {
		return byExtension
	}
	const normalizedMime = mime.toLowerCase()
	if (normalizedMime.startsWith('image/')) {
		return 'image'
	}
	if (normalizedMime === 'application/pdf') {
		return 'pdf'
	}
	return 'other'
}

export function filePreviewKind(name: string): FilePreviewKind | null {
	const extension = fileExtension(name).toLowerCase()
	const kind = EXTENSION_KIND[extension]
	if (kind === 'image') {
		return 'image'
	}
	if (kind === 'pdf') {
		return 'pdf'
	}
	if (TEXT_PREVIEW_EXTENSIONS.has(extension)) {
		return 'text'
	}
	if (AUDIO_PREVIEW_EXTENSIONS.has(extension)) {
		return 'audio'
	}
	if (VIDEO_PREVIEW_EXTENSIONS.has(extension)) {
		return 'video'
	}
	return null
}
