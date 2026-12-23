const errorBox = document.querySelector('#err')
const login = document.querySelector('#login')
const settings = document.querySelector('[action="/settings"]')
const redirect = location.origin + location.pathname
login.onsubmit = event => {
  event.preventDefault()
  const state = crypto.randomUUID()
  sessionStorage.setItem('oauth',state)
  location.href = 'https://www.donationalerts.com/oauth/authorize?' + new URLSearchParams({
    client_id:login.elements.client.value, redirect_uri:redirect, response_type:'token',
    scope:'oauth-donation-index',state
  })
}
async function post(url, body) {
  errorBox.textContent = ''
  try {
    const result = await fetch(url,{method:'POST',body})
    if (!result.ok) throw Error(await result.text())
    return true
  } catch (error) { errorBox.textContent = error.message }
}
if (location.hash) {
  const params = new URLSearchParams(location.hash.slice(1))
  history.replaceState(null,'',redirect)
  const state = sessionStorage.getItem('oauth')
  sessionStorage.removeItem('oauth')
  if (state && params.get('state')===state && params.has('access_token')) {
    post('/token',new URLSearchParams({token:params.get('access_token')}))
  } else errorBox.textContent = 'Авторизация не подтверждена'
}
const result = document.querySelector('#result')
settings.oninput = () => {
  result.textContent = ''
  const [start, step] = ['start','step'].map(name => {
    const raw = settings.elements[name].value
    return /^[0-9]{1,9}([.,][0-9]{1,2})?$/.test(raw) ? Math.round(Number(raw.replace(',','.'))*100) : 0
  })
  document.querySelector('#prices').textContent = start && step
    ? [start,start+step,start+2*step].map(n => (n/100).toLocaleString('ru-RU')+' ₽').join(' → ')
    : 'Введите положительные суммы с точностью до копейки'
}
for (const form of document.querySelectorAll('form[action]')) {
  form.onsubmit = async event => {
    event.preventDefault()
    const reset = event.submitter?.hasAttribute('formaction')
    if (reset && !confirm('Сбросить весь прогресс и начать с первой рюмки?')) return
    result.textContent = ''
    const data = new URLSearchParams(new FormData(form))
    for (const el of form.querySelectorAll('button,input')) el.disabled = true
    if (await post(reset ? '/reset' : form.action,data)) {
      if (form===settings) result.textContent = reset ? 'Начали с первой рюмки' : 'Настройки сохранены'
      else form.reset()
    }
    for (const el of form.querySelectorAll('button,input')) el.disabled = false
  }
}
let init = true
async function refresh() {
  const status = document.querySelector('#status')
  try {
    const g = await (await fetch('/state')).json()
    status.textContent = g.Status
    if (init) {
      settings.elements.start.value = g.Start/100
      settings.elements.step.value = g.Step/100
      settings.oninput()
      init = false
    }
  } catch { status.textContent = 'Нет связи с локальным сервером' }
  setTimeout(refresh,2000)
}
refresh()
