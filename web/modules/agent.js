import { state as S, api, esc, toast, request, patch, byID, changed, confirmAction, showModal } from '../ui.js'
import { renderManager, manageActions, refreshQuotas } from '../manage.js'
import { renderSuppliers, supplierActions } from '../suppliers.js'
import { profileEditor, launchEditor, saveLaunches, setupAgent, importForm } from './agent-forms.js'

export async function render(main, first) {
  if (S.page === 'suppliers') renderSuppliers(main, first)
  else {
    renderManager(main, first)
    if (S.id === 'clients') await refreshQuotas(main)
  }
}

export async function refreshModule(main, changes) {
  if (S.page !== 'agents' || S.id !== 'clients') return
  if (changes.installation) {
    const hash = location.hash
    const providers = await request('providers')
    if (hash !== location.hash) return
    S.providers = S.data.agents = providers
    renderManager(main, false)
  }
  if (changes.installation || changes.projects.size || changes.steps.size) await refreshQuotas(main)
}

export async function change(el) {
  if (el.dataset.launch) {
    const provider = byID(S.providers, el.dataset.launch)
    try {
      await saveLaunches(provider, { ...provider.launches, activeId: el.value })
    } catch (err) {
      el.value = provider.launches.activeId
      el.dispatchEvent(new Event('input', { bubbles: true }))
      toast(err.message, true)
    }
  }
}

export const actions = {
  ...supplierActions,
  'profile-new': () => profileEditor(),
  'profile-edit': ({ id }) => profileEditor(byID(S.profiles, id)),
  'profile-copy': ({ id }) => {
    const p = byID(S.profiles, id)
    profileEditor({ name: p.name + ' 副本', value: p.value })
  },
  'profile-default': async ({ id }) => {
    await patch('projects/' + S.project.id, { defaultProfileId: id })
    toast('已设置当前项目的默认代理')
    changed()
  },
  'launch-edit': ({ agent }) => launchEditor(byID(S.providers, agent)),
  setup: ({ agent }) => setupAgent(agent),
  ...manageActions,
  import: () => importForm(),
  source: ({ source }) => importForm(source),
  test: async ({ ext }, el) => {
    const old = el.innerHTML
    el.innerHTML = '<span class="spinner"></span>正在连接'
    try {
      const tools = await api('mcp/test?id=' + encodeURIComponent(ext), 'POST')
      showModal(
        '连接成功',
        `<div class="modal-body"><p>${esc(byID(S.data.extensions, ext).name)} 提供 ${tools?.length || 0} 个工具</p>
 <div class="choices">${(tools || []).map((t) => `<code>${esc(t)}</code>`).join('')}</div></div>`
      )
    } finally {
      el.innerHTML = old
    }
  },
  'remove-ext': async ({ ext }) => {
    if (
      !(await confirmAction(
        '移除扩展？',
        '将从看板移除「' + byID(S.data.extensions, ext).name + '」。已保存的原始文件会保留。',
        '移除'
      ))
    )
      return
    await request('extensions/' + encodeURIComponent(ext), 'DELETE')
    toast('已移除扩展')
    changed()
  },
}
