const byId = id => document.getElementById(id)
const rub = n => (n/100).toLocaleString('ru-RU')
function label(id, value, width) {
  const el = byId(id)
  el.textContent = value
  el.removeAttribute('textLength')
  if (el.getComputedTextLength() > width) {
    el.setAttribute('lengthAdjust', 'spacingAndGlyphs')
    el.setAttribute('textLength', width)
  }
}
function ignite() {
  const flames = byId('flames')
  flames.classList.remove('burn')
  flames.getBoundingClientRect()
  flames.classList.add('burn')
}
let level = 0, target = 0, frame
function pour(fraction) {
  if (fraction === target) {
    if (fraction === 1 && level === 1) ignite()
    return
  }
  byId('flames').classList.remove('burn')
  target = fraction
  cancelAnimationFrame(frame)
  const from = level
  const start = performance.now()
  function draw(now) {
    const t = Math.min(1, Math.max(0, (now-start)/1100))
    level = t === 1 ? fraction : from + (fraction-from)*(1-(1-t)**3)
    const y = 321 - 200*level
    const tilt = 9*Math.sin(t*5*Math.PI)*(1-t)*Math.min(1,level*10)
    byId('drink').setAttribute('d', `M130 ${y-tilt} L350 ${y+tilt} V330H130Z`)
    const surface = byId('surface')
    surface.setAttribute('visibility', level ? 'visible' : 'hidden')
    surface.setAttribute('transform', `translate(240 ${y}) rotate(${Math.atan(tilt/110)*180/Math.PI}) scale(1 ${Math.min(1,level*12)}) translate(-240 0)`)
    byId('percent').textContent = Math.floor(100*level+1e-9)+'%'
    if (t < 1) frame = requestAnimationFrame(draw)
    else if (fraction === 1) ignite()
  }
  frame = requestAnimationFrame(draw)
}
let previous
async function update() {
  try {
    const g = await (await fetch('/state')).json()
    const show = g.Shows?.[0]
    if (show && previous === show.Until) return
    const cap = show ? show.Cap : g.Start + g.Done*g.Step
    const value = show ? cap : g.Balance
    pour(value/cap)
    label('amount',rub(value)+' / '+rub(cap)+' ₽',283)
    label('queue','РЮМКА №'+(show ? (cap-g.Start)/g.Step+1 : g.Done+1),350)
    const banner = byId('alert')
    banner.classList.remove('show')
    if (show) {
      label('message',show.Shots>1 ? 'MULTISHOT ×'+show.Shots : 'SHOT!',366)
      banner.getBoundingClientRect()
      banner.classList.add('show')
    }
    previous = show?.Until
  } catch (error) { console.warn(error) }
  finally { setTimeout(update,350) }
}
update()
