import { $, button, byID, esc, iconButton, option, request, select, toast } from '../ui.js'
import { stepLabel } from './cards.js'

const pageSize = 50

async function steps(s, query) {
  // 节点只到达一次的短流程通常已包含完整时间线。
  if (!query.nodeId && s.steps.length === s.detail.stepCount && s.steps.length <= pageSize) {
    const items = query.errors ? s.steps.filter((st) => st.error) : s.steps
    if (!query.around || byID(items, query.around)) return { items }
  }
  return request('runs/' + s.id + '/steps?' + new URLSearchParams(query))
}

function pager(page, action, label) {
  const move = (direction, name, image, enabled) =>
    iconButton(action, name + label, image, `data-direction="${direction}" ${enabled ? '' : 'disabled'}`)
  return move('before', '上一页', 'left', page.hasBefore) + move('after', '下一页', 'right', page.hasAfter)
}

function cursor(page, direction) {
  return direction === 'before' ? { before: page.items[0].id } : { after: page.items.at(-1).id }
}

function timelineHTML(s, page, errors) {
  const { stepCount, errorCount } = s.detail
  const filter = (key, name, active) =>
    button('step-filter', name, '', 'step-filter', `data-filter="${key}" aria-pressed="${active}"`)
  const filters = errorCount
    ? filter('all', '全部 ' + stepCount, !errors) + filter('errors', '错误 ' + errorCount, errors)
    : `<b>共 ${stepCount} 步</b>`
  const navigation = page.hasBefore || page.hasAfter
    ? `<div class="step-pager">
      ${button('step-page', '最早', '', 'text-btn', 'data-direction="first"' + (page.hasBefore ? '' : ' disabled'))}
      ${pager(page, 'step-page', '步骤')}
      ${button('step-page', '最新', '', 'text-btn', 'data-direction="last"' + (page.hasAfter ? '' : ' disabled'))}
    </div>` : ''
  return `<div class="step-tools"><div class="row">${filters}</div>${navigation}</div>` +
    page.items.map((st) => {
      const node = s.layout[st.nodeId]
      return `<button class="visit ${st.phase}" data-do="step" data-step="${st.id}" aria-pressed="${s.visit?.id === st.id}">
        <span class="dot"></span><span>${esc(node.name)}<small>#${st.id} · 分支 ${esc(st.branchId.slice(0, 5))} · ${stepLabel(node.kind, st)}</small>
        ${errors ? `<small class="step-error">${esc(st.error.message)}</small>` : ''}</span></button>`
    }).join('')
}

// 画布摘要、时间线和所选节点的到达记录各有用途。翻页不改变画布状态或正在看的步骤。
export function setupReplay(s) {
  const host = $('#timeline')
  const visible = () => !host.hidden && $('#workspace').classList.contains('with-left')
  let page, loading, visits
  let errors = false
  let follow = true
  let stale = false

  function highlight() {
    const current = host.querySelector('.visit[aria-pressed=true]')
    current?.setAttribute('aria-pressed', 'false')
    const target = s.visit && host.querySelector(`[data-step="${s.visit.id}"]`)
    if (!target) return
    target.setAttribute('aria-pressed', 'true')
    target.scrollIntoView({ block: 'center' })
  }

  async function load(query = {}, onlyErrors = errors, keepPosition = false) {
    stale = false
    const pending = steps(s, onlyErrors ? { ...query, errors: true } : query)
    loading = pending
    if (!page) host.innerHTML = '<small>正在读取执行步骤…</small>'
    try {
      const result = await pending
      if (loading !== pending || !host.isConnected) return
      errors = onlyErrors
      page = result
      const scroll = host.scrollTop
      host.innerHTML = timelineHTML(s, page, errors)
      if (keepPosition && !follow) host.scrollTop = scroll
      else if (query.around) highlight()
      else host.scrollTop = follow ? host.scrollHeight : 0
      return page
    } catch (err) {
      if (!host.isConnected || loading !== pending) return
      const message = err.status === 404 && query.around ? '本次执行中没有这个步骤' : err.message
      if (!page) host.innerHTML = button('step-page', '重新读取步骤', 'refresh', 'text-btn', 'data-direction="last"')
      toast(message, true)
    } finally {
      if (loading === pending) {
        loading = null
        if (stale && host.isConnected) refreshTimeline()
      }
    }
  }

  function selected() {
    if (s.visit) follow = false
    if (!visible()) return
    if (s.visit && (stale || !byID(page?.items, s.visit.id)))
      return load({ around: s.visit.id }, errors && !!s.visit.error)
    if (!page) return load()
    if (stale) return refreshTimeline()
    highlight()
  }

  async function choose(id) {
    let step = byID(s.steps, id) || byID(page?.items, id)
    if (!step) {
      follow = false
      step = byID((await load({ around: id }, false))?.items, id)
    }
    if (step) s.focus(step.nodeId, step)
  }

  function refreshTimeline() {
    // 实时更新不抢占用户的翻页请求。面板收起时，等再次打开才取新步骤。
    if (!visible() || loading) {
      stale = true
      return
    }
    if (!page) return selected()
    if (host.scrollTop + host.clientHeight < host.scrollHeight - 2) follow = false
    // 在旧页按首个编号续读。别的执行也会分配步骤编号，不能按页码计算位置。
    const query = follow || !page.items.length ? {} : { after: page.items[0].id - 1 }
    return load(query, errors, true)
  }

  async function arrivals(node, slot) {
    const current = s.visit
    // 普通短流程中，画布可能已包含全部到达记录。
    if (s.steps.length === s.detail.stepCount && node.steps.length <= pageSize)
      visits = { node, page: { items: node.steps } }
    if (visits?.node !== node || !byID(visits.page.items, current.id)) {
      try {
        const result = await steps(s, { nodeId: node.id, around: current.id })
        if (!slot.isConnected) return
        visits = { node, page: result }
      } catch (err) {
        if (slot.isConnected) slot.textContent = err.message
        return
      }
    }
    const { items, hasBefore, hasAfter } = visits.page
    const choices = items.map((st) =>
      option(st.id, `步骤 ${st.id}，分支 ${st.branchId.slice(0, 5)} ${stepLabel(s.layout[st.nodeId].kind, st)}`, current.id)
    ).join('')
    const buttons = hasAfter || hasBefore ? pager(visits.page, 'visit-page', '到达记录') : ''
    slot.innerHTML = select('visit', '选择到达记录', choices) + buttons
    slot.querySelector('select').onchange = (e) =>
      s.selected([node.id], null, byID(items, Number(e.target.value)))
  }

  const actions = {
    step: ({ step }) => choose(Number(step)),
    'step-page': ({ direction }) => {
      follow = direction === 'last'
      return load(follow ? {} : direction === 'first' ? { after: 0 } : cursor(page, direction))
    },
    'step-filter': ({ filter }) => {
      follow = true
      return load({}, filter === 'errors')
    },
    'visit-page': async ({ direction }) => {
      const current = visits
      const { node, page } = current
      const next = await steps(s, { nodeId: node.id, ...cursor(page, direction) })
      if (visits !== current || s.ids[0] !== node.id) return
      visits = { node, page: next }
      s.selected([node.id], null, next.items.at(direction === 'before' ? -1 : 0))
    },
  }
  function refresh() {
    visits = null
    return refreshTimeline()
  }
  return { actions, choose, selected, refresh, arrivals }
}
