import {
  state as S, moduleEnabled, esc, button, iconButton, actionLink, request, changed, modalForm,
  patch, projectPath, documentRoute, option, select, toast,
} from '../ui.js'
import { documentChoices, documentOptions } from './document-options.js'

export const actions = {
  'link-document': async ({ id }) => {
    const pid = S.project.id
    const [choices, linked] = await Promise.all([documentChoices(pid), request(projectPath('documents?taskId=' + id))])
    const used = new Set(linked.map(d => d.id))
    choices.documents = choices.documents.filter(d => !used.has(d.id))
    if (!choices.documents.length) {
      toast(used.size ? '已关联全部文档' : '请先在项目文档中新建文档')
      return
    }
    const selected = choices.documents.length === 1 ? choices.documents[0].id : null
    modalForm('关联文档',
      select('documentId', '项目文档', option('', '请选择文档') + documentOptions(selected, choices), 'required'),
      '关联', async data => {
        await patch('projects/' + pid + '/documents/' + data.get('documentId'), { action: 'link', taskId: Number(id) })
        changed(pid)
      })
  },
  'unlink-document': async ({ id, documentId }) => {
    await patch(projectPath('documents/' + documentId), { action: 'unlink', taskId: Number(id) })
    changed(S.project.id)
    toast('已解除文档关联')
  },
}

export function linkedDocuments(t, documents) {
  if (!moduleEnabled('document')) return ''
  return `
    <section class="stack"><div class="row spread"><h3>关联文档</h3>
      ${button('link-document', '添加关联', 'plus', 'text-btn', `data-id="${t.id}"`)}</div>
      ${documents.map(d => `<div class="row detail-document">
        ${actionLink(documentRoute(t.projectId, d.id), d.title, 'file', 'text-btn')}
        <small>v${d.version}</small><span class="space"></span>
        ${iconButton('unlink-document', '解除与「' + d.title + '」的关联', 'close', `data-id="${t.id}" data-document-id="${esc(d.id)}"`)}
      </div>`).join('') || '<small>还没有关联文档</small>'}</section>`
}
