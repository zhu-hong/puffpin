import { afterEach, beforeEach, vi } from 'vitest'

const {
	requestMock,
	putUploadBlobMock,
	sendChatFileMock,
	hashFileMock,
	pickFilesMock,
	toastAddMock,
} = vi.hoisted(() => ({
	requestMock: vi.fn(),
	putUploadBlobMock: vi.fn(),
	sendChatFileMock: vi.fn(),
	hashFileMock: vi.fn(),
	pickFilesMock: vi.fn(),
	toastAddMock: vi.fn(),
}))

vi.mock('./http', async () => {
	const { ApiError } = await import('./http-core')
	return {
		ApiError,
		request: (...args: unknown[]) => requestMock(...args),
		putUploadBlob: (...args: unknown[]) => putUploadBlobMock(...args),
	}
})
vi.mock('./chat-session', () => ({
	sendChatFile: (...args: unknown[]) => sendChatFileMock(...args),
}))
vi.mock('./chat-hash', () => ({
	hashFileSha256: (...args: unknown[]) => hashFileMock(...args),
}))
vi.mock('./chat-hash-plan', async (importOriginal) => {
	const actual = await importOriginal<typeof import('./chat-hash-plan')>()
	return {
		...actual,
		HASH_SAMPLE_BLOCK_SIZE: 4,
		sliceFileChunks: (file: Blob) => actual.sliceFileChunks(file, 4),
	}
})
vi.mock('@/components/ui/toast', () => ({
	toast: { add: (...args: unknown[]) => toastAddMock(...args) },
}))
vi.mock('../../bindings/local/puffpin/internal/service/fileservice', () => ({
	PickFiles: (...args: unknown[]) => pickFilesMock(...args),
}))

import { useChatFileStore } from './chat-file-store'

type CallOptions = {
	silent?: boolean
	signal?: AbortSignal
	timeoutMs?: number
}
type RequestHandler = (
	path: string,
	init?: RequestInit,
	options?: CallOptions,
) => Promise<unknown> | unknown
type PutOptions = {
	signal?: AbortSignal
	timeoutMs?: number
	onProgress?: (loaded: number, total: number) => void
}
type PutHandler = (
	path: string,
	blob: Blob,
	options?: PutOptions,
) => Promise<void> | void

type Status = {
	id: string
	name: string
	size: number
	mime: string
	hash: string
	state: 'uploading' | 'ready'
	chunks: number
	chunkSize: number
	receivedChunks: number[]
}

const ID = 'a'.repeat(32)
const NEW_ID = 'b'.repeat(32)
const READY_ID = 'c'.repeat(32)
const HASH = 'a'.repeat(64)

const SIZE = 12
const CHUNK_SIZE = 4
const LAST_MODIFIED = 17_000_000_000

function mockRequest(handler: RequestHandler): void {
	requestMock.mockImplementation(
		async (path: string, init?: RequestInit, options?: CallOptions) =>
			handler(path, init, options),
	)
}

function mockPut(handler: PutHandler): void {
	putUploadBlobMock.mockImplementation(
		async (path: string, blob: Blob, options?: PutOptions) =>
			handler(path, blob, options),
	)
}

function installStorage(
	initial: Record<string, string> = {},
): Map<string, string> {
	const data = new Map(Object.entries(initial))
	vi.stubGlobal('window', {})
	vi.stubGlobal('localStorage', {
		get length() {
			return data.size
		},
		key: (index: number) => Array.from(data.keys())[index] ?? null,
		getItem: (key: string) => data.get(key) ?? null,
		setItem: (key: string, value: string) => {
			data.set(key, value)
		},
		removeItem: (key: string) => {
			data.delete(key)
		},
	})
	return data
}

function makeFile(
	name = 'a.bin',
	content = '0123456789ab',
	lastModified = LAST_MODIFIED,
): File {
	return new File([content], name, {
		type: 'application/octet-stream',
		lastModified,
	})
}

async function waitFor(check: () => boolean, timeout = 4000): Promise<void> {
	const started = Date.now()
	while (Date.now() - started < timeout) {
		if (check()) {
			return
		}
		await new Promise((resolve) => setTimeout(resolve, 5))
	}
	throw new Error('等待条件超时')
}

function uploadingStatus(overrides: Partial<Status> = {}): Status {
	return {
		id: ID,
		name: 'a.bin',
		size: SIZE,
		mime: 'application/octet-stream',
		hash: HASH,
		state: 'uploading',
		chunks: 3,
		chunkSize: CHUNK_SIZE,
		receivedChunks: [],
		...overrides,
	}
}

function completeMeta(id: string) {
	return { id, name: 'a.bin', size: SIZE, mime: 'application/octet-stream' }
}

function defaultRequestHandler(
	overrides: Partial<Record<string, RequestHandler>> = {},
) {
	return async (path: string, init?: RequestInit, options?: CallOptions) => {
		const method = init?.method ?? 'GET'
		const key = `${method} ${path}`
		const override = overrides[key]
		if (override) {
			return override(path, init, options)
		}
		if (path === '/api/chat/files' && method === 'POST') {
			return uploadingStatus()
		}
		if (path.endsWith('/complete') && method === 'POST') {
			return completeMeta(ID)
		}
		if (method === 'DELETE') {
			return undefined
		}
		throw new Error(`unexpected request ${key}`)
	}
}

function chunkIndex(path: string): number {
	const match = path.match(/\/chunks\/(\d+)$/)
	if (!match) {
		throw new Error(`not a chunk path: ${path}`)
	}
	return Number(match[1])
}

beforeEach(() => {
	useChatFileStore.setState({ uploads: [], downloads: {} })
	requestMock.mockReset()
	putUploadBlobMock.mockReset()
	sendChatFileMock.mockReset()
	hashFileMock.mockReset()
	pickFilesMock.mockReset()
	toastAddMock.mockReset()
	sendChatFileMock.mockReturnValue(true)
	hashFileMock.mockResolvedValue(HASH)
	mockPut(async () => {})
	mockRequest(defaultRequestHandler())
})
afterEach(() => {
	vi.unstubAllGlobals()
})

export {
	CHUNK_SIZE,
	chunkIndex,
	completeMeta,
	defaultRequestHandler,
	HASH,
	hashFileMock,
	ID,
	installStorage,
	makeFile,
	mockPut,
	mockRequest,
	NEW_ID,
	pickFilesMock,
	putUploadBlobMock,
	READY_ID,
	requestMock,
	SIZE,
	type Status,
	sendChatFileMock,
	toastAddMock,
	uploadingStatus,
	waitFor,
}
