const errorBox = document.querySelector('#err')
const settings = document.querySelector('[action="/settings"]')
async function post(url, body) {
  errorBox.textContent = ''
  try {
    const result = await fetch(url,{method:'POST',body})
    if (!result.ok) throw Error(await result.text())
    return true
  } catch (error) { errorBox.textContent = error.message }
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
    const action = event.submitter?.getAttribute('formaction') || form.getAttribute('action')
    const reset = action === '/reset'
    if (reset && !confirm('Сбросить весь прогресс и начать с первой рюмки?')) return
    result.textContent = ''
    const data = action === '/disconnect' ? null : new URLSearchParams(new FormData(form))
    for (const el of form.querySelectorAll('button,input')) el.disabled = true
    if (await post(action,data)) {
      if (form===settings) result.textContent = reset ? 'Начали с первой рюмки' : 'Настройки сохранены'
      else form.reset()
      if (action === '/widget' || action === '/disconnect') {
        document.querySelector('#status').textContent = action === '/widget' ? 'Подключение…' : 'DonationAlerts отключён'
      }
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
