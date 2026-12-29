// 对比稿始终使用改版前的页面和行号，后续调整正式界面不影响历史参照。
import { execFileSync } from 'node:child_process'

const revision = 'bcef467e4eab597103160b10661f391b5972ac26'
const git = (...args) => execFileSync('git', args, { cwd: new URL('../../', import.meta.url), encoding: 'utf8' })
export const source = file => git('show', revision + ':' + file)
export const scripts = git('ls-tree', '-r', '--name-only', revision + ':web')
  .split('\n').filter(file => file.endsWith('.js') && !file.startsWith('vendor/'))
