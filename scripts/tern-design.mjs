import { execFile, execFileSync, spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { mkdtempSync, readFileSync, renameSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

const run = promisify(execFile)
const directory = fileURLToPath(new URL('../docs/design/tern/', import.meta.url))
const repo = 'stencil-hq/tern'
const skill = '.omp/skills/native-app-design'
const sources = {
  'native-app-design.md': `${skill}/SKILL.md`,
  'touches.md': `${skill}/references/touches.md`,
  LICENSE: 'LICENSE',
}
const files = Object.keys(sources)
const commit = /^[0-9a-f]{40}$/
const normalize = text => text.replaceAll('\r\n', '\n')
const read = name => normalize(readFileSync(join(directory, name), 'utf8'))
const digest = text => createHash('sha256').update(text).digest('hex')

function latest() {
  const ref = execFileSync('git', ['ls-remote', '--exit-code', `https://github.com/${repo}.git`, 'refs/heads/main'], {
    encoding: 'utf8', timeout: 30000,
  })
  return ref.split('\t')[0]
}

async function download(revision) {
  const entries = await Promise.all(files.map(async name => {
    const url = `https://raw.githubusercontent.com/${repo}/${revision}/${sources[name]}`
    const { stdout } = await run('curl', ['-q', '-fsS', '--max-time', '30', url], { encoding: 'utf8' })
    if (name === 'LICENSE' ? !stdout.trim() : !/^# /m.test(stdout)) {
      throw new Error(`无法识别上游文件：${url}`)
    }
    return [name, normalize(stdout)]
  }))
  return Object.fromEntries(entries)
}

function diff(name, text) {
  const result = spawnSync('git', ['diff', '--no-index', '--no-ext-diff', '--no-color', '--', name, '-'], {
    cwd: directory, input: text, encoding: 'utf8', maxBuffer: 4 * 1024 * 1024,
  })
  if (result.error) throw result.error
  if (result.status !== 1) throw new Error(`无法比较 ${name}：${result.stderr}`)
  // 上游是外部文本，不把终端控制序列传给终端。
  process.stdout.write(result.stdout.replace(/[\x00-\x08\x0b-\x1f\x7f-\x9f]/g, ''))
}

function update(revision, remote, changed) {
  if (!/^MIT License\s/.test(remote.LICENSE)) {
    throw new Error('上游不再标注 MIT 许可，停止同步，请先复核授权。')
  }
  const sha256 = Object.fromEntries(files.map(name => [name, digest(remote[name])]))
  const stage = mkdtempSync(join(directory, '.sync-'))
  try {
    for (const name of changed) writeFileSync(join(stage, name), remote[name])
    writeFileSync(join(stage, 'version.json'), `${JSON.stringify({ revision, sha256 }, null, 2)}\n`)
    // 备齐全部文件后再替换，版本记录最后写入。
    for (const name of [...changed, 'version.json']) renameSync(join(stage, name), join(directory, name))
  } finally {
    rmSync(stage, { recursive: true, force: true })
  }
}

async function main([action = 'check', target, ...extra]) {
  if (extra.length || !(action === 'sync' ? commit.test(target) : ['check', 'verify'].includes(action) && target === undefined)) {
    throw new Error('用法：node scripts/tern-design.mjs verify | check | sync <40 位提交号>')
  }
  const { revision, sha256 } = JSON.parse(read('version.json'))
  if (!commit.test(revision)) throw new Error('版本记录中的提交号无效。')
  for (const name of files) {
    if (digest(read(name)) !== sha256[name]) throw new Error(`本地快照有改动：${name}，请先处理差异。`)
  }
  const reviewed = read('../README.md').includes(`已复核的 Tern 提交：\`${revision}\``)
  if (!reviewed) console.log(`中文规范待复核：${revision}`)
  if (action !== 'verify') {
    const next = target ?? latest()
    if (!commit.test(next)) throw new Error('无法确定 Tern main 的提交号。')
    if (next !== revision) {
      const remote = await download(next)
      const changed = files.filter(name => digest(remote[name]) !== sha256[name])
      if (changed.length) {
        console.log(`${revision} → ${next}：${changed.join('、')}`)
        if (action === 'check') {
          for (const name of changed) diff(name, remote[name])
          console.log(`确认差异和许可后同步：node scripts/tern-design.mjs sync ${next}`)
          return 1
        }
        update(next, remote, changed)
        console.log('原文已同步。请复核 docs/design/README.md，更新复核提交号并运行 verify。')
        return 0
      }
    }
    console.log(`与上游 ${next} 的规范及许可一致。`)
  }
  console.log(`本地快照校验通过：${revision}`)
  return reviewed ? 0 : 1
}

try {
  process.exitCode = await main(process.argv.slice(2))
} catch (error) {
  console.error(error)
  process.exitCode = 2
}
