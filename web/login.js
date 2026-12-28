import { icon } from './icons.js'

const form = document.querySelector('form')
const password = form.elements.password
const toggle = document.querySelector('#toggle')
const submit = form.querySelector('[type=submit]')
const error = document.querySelector('#error')

toggle.innerHTML = icon('eye')
toggle.onclick = () => {
  const show = password.type === 'password'
  password.type = show ? 'text' : 'password'
  toggle.title = show ? '隐藏密码' : '显示密码'
  toggle.setAttribute('aria-label', toggle.title)
  toggle.innerHTML = icon(show ? 'eyeOff' : 'eye')
}

form.oninput = () => { error.textContent = '' }
form.onsubmit = async (event) => {
  event.preventDefault()
  error.textContent = ''
  submit.disabled = true
  submit.textContent = '正在登录…'
  try {
    const response = await fetch(form.action, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(Object.fromEntries(new FormData(form))),
    })
    if (response.ok) {
      location.reload()
      return
    }
    if (response.status === 401) {
      error.textContent = (await response.json()).error
      password.focus()
      password.select()
    } else {
      error.textContent = response.status === 403 ? await response.text() : '暂时无法登录，请稍后重试。'
    }
  } catch {
    error.textContent = '无法连接看板，请检查网络后重试。'
  }
  submit.disabled = false
  submit.textContent = '登录'
}
