const errorBox = document.querySelector('#err')
const login = document.querySelector('#login')
const resetForm = document.querySelector('[action="/reset"]')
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
for (const form of document.querySelectorAll('form[action]')) {
  form.onsubmit = async event => {
    event.preventDefault()
    if (form===resetForm && !confirm('Сбросить весь прогресс и начать с первой рюмки?')) return
    const button = form.querySelector('button')
    button.disabled = true
    if (await post(form.action,new URLSearchParams(new FormData(form))) && form!==resetForm) form.reset()
    button.disabled = false
  }
}
let init = true
async function refresh() {
  const status = document.querySelector('#status')
  try {
    const g = await (await fetch('/state')).json()
    status.textContent = g.Status
    if (init) {
      resetForm.elements.start.value = g.Start/100
      resetForm.elements.step.value = g.Step/100
      init = false
    }
  } catch { status.textContent = 'Нет связи с локальным сервером' }
  setTimeout(refresh,2000)
}
refresh()
