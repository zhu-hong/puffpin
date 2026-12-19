import { describe, expect, it } from 'vitest'
import { httpsCaDownloadURL } from './https'

describe('httpsCaDownloadURL', () => {
	it('按当前 API 入口拼出 CA 下载地址', () => {
		expect(
			httpsCaDownloadURL('http://127.0.0.1:12138', '/api/https/ca.crt'),
		).toBe('http://127.0.0.1:12138/api/https/ca.crt')
		expect(
			httpsCaDownloadURL('https://192.168.1.10:12138', '/api/https/ca.crt'),
		).toBe('https://192.168.1.10:12138/api/https/ca.crt')
	})
})
