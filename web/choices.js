// 表单和动态选项仍由原字段管理，少量候选在旁边平铺，和键盘输入共用同一套事件。
function syncSelection(select) {
  const group = select.nextElementSibling
  if (!group?.classList.contains('direct-choices')) return
  const active = select.selectedIndex
  const keys = [...group.children]
  for (const [i, key] of keys.entries()) {
    const option = select.options[i]
    key.setAttribute('aria-pressed', String(i === active))
    const placeholder = select.required && !option.value && !i
    key.disabled = select.disabled || option.disabled || placeholder
    key.hidden = option.hidden || (placeholder && keys.length > 1)
  }
  group.hidden = select.hidden
  if (select.validity.valid) group.removeAttribute('aria-invalid')
}

function present(select) {
  const options = [...select.options]
  const old = select.nextElementSibling
  const useButtons = options.length > 0 && options.length <= 6 && !select.multiple
  select.classList.toggle('choice-source', useButtons)
  if (old?.classList.contains('direct-choices')) old.remove()
  if (!useButtons) return
  const group = document.createElement('span')
  group.className = 'direct-choices'
  group.setAttribute('role', 'group')
  group.setAttribute('aria-label', select.getAttribute('aria-label') || select.labels[0]?.textContent.trim() || select.name)
  if (select.hasAttribute('aria-describedby')) group.setAttribute('aria-describedby',select.getAttribute('aria-describedby'))
  for (const option of options) {
    const key = document.createElement('button')
    key.type = 'button'
    key.textContent = option.label
    key.onclick = () => {
      if (option.selected) return
      select.selectedIndex = option.index
      syncSelection(select)
      select.dispatchEvent(new Event('input', { bubbles:true }))
      select.dispatchEvent(new Event('change', { bubbles:true }))
    }
    group.append(key)
  }
  select.after(group)
  syncSelection(select)
}

export function bindChoices() {
  // 供应商、节点类型等表单会在填写过程中重建选项，不只在首次打开时创建控件。
  const observer = new MutationObserver(records => {
    const pending = new Set()
    for (const {target, addedNodes} of records) {
      if (target instanceof HTMLSelectElement) pending.add(target)
      else if (target instanceof HTMLOptionElement) pending.add(target.closest('select'))
      for (const node of addedNodes) {
        if (!(node instanceof HTMLElement) || node.classList.contains('direct-choices')) continue
        if (node instanceof HTMLSelectElement) pending.add(node)
        else for (const select of node.querySelectorAll('select')) pending.add(select)
      }
    }
    for (const select of pending) if (select?.isConnected) present(select)
  })
  observer.observe(document.body, { childList:true, subtree:true, attributeFilter:['disabled','selected','required','hidden'] })
  for (const type of ['change','input']) document.addEventListener(type, e => {
    if (e.target instanceof HTMLSelectElement) syncSelection(e.target)
  })
  document.addEventListener('reset', e => {
    queueMicrotask(() => e.target.querySelectorAll('select.choice-source').forEach(syncSelection))
  })
  document.addEventListener('invalid', e => {
    if (!e.target.matches('select.choice-source')) return
    e.preventDefault()
    const group = e.target.nextElementSibling
    group.setAttribute('aria-invalid','true')
    group.querySelector('button:enabled:not([hidden])')?.focus()
  }, true)
}
