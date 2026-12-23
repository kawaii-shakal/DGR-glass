const byId = id => document.getElementById(id)
const rub = n => (n/100).toLocaleString('ru-RU')
let topY = 121, bottomY = 321
const fireFrames = []

async function loadImage(name) {
  const image = new Image()
  image.src = '/skin/' + name
  try {
    await image.decode()
    return image
  } catch {
    console.warn('Не удалось загрузить', name)
  }
}

function fitMask(image) {
  const canvas = document.createElement('canvas')
  canvas.width = canvas.height = 480
  const ctx = canvas.getContext('2d')
  ctx.drawImage(image,0,0,480,480)
  const pixels = ctx.getImageData(0,0,480,480).data
  let first = 480, last = -1, radius = 112
  for (let y = 0; y < 480; y++) {
    for (let x = 0; x < 480; x++) {
      if (!pixels[4*(480*y+x)+3]) continue
      first = Math.min(first,y)
      last = y
      radius = Math.max(radius,Math.abs(x-240)+1)
    }
  }
  if (last <= first) return false
  // Leave space for the surface ellipse at the rim.
  topY = Math.min(first+9,last)
  bottomY = last+1
  byId('surface').querySelector('ellipse').setAttribute('rx',radius)
  byId('amber').setAttribute('y1',bottomY)
  byId('amber').setAttribute('y2',topY)
  return true
}

async function loadSkin() {
  const files = await (await fetch('/skin')).json()
  for (const layer of ['back','front','mask']) {
    const name = [layer+'.png',layer+'.svg'].find(file => files.includes(file))
    if (!name) continue
    const image = await loadImage(name)
    if (image && (layer !== 'mask' || fitMask(image))) {
      byId(layer).setAttribute('href',image.src)
    }
  }
  const images = await Promise.all(files.filter(name => name.startsWith('fire-')).map(loadImage))
  for (const image of images) {
    if (!image) continue
    byId('frames').append(image)
    fireFrames.push(image)
  }
}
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
  if (fireFrames.length) {
    const duration = 1500 / fireFrames.length
    fireFrames.forEach((image, i) => {
      image.animate({opacity:[1,1]}, {duration,delay:i*duration})
    })
    return
  }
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
  for (const image of fireFrames) {
    for (const animation of image.getAnimations()) animation.cancel()
  }
  target = fraction
  cancelAnimationFrame(frame)
  const from = level
  const start = performance.now()
  function draw(now) {
    const t = Math.min(1, Math.max(0, (now-start)/1100))
    level = t === 1 ? fraction : from + (fraction-from)*(1-(1-t)**3)
    const y = bottomY - (bottomY-topY)*level
    const tilt = 9*Math.sin(t*5*Math.PI)*(1-t)*Math.min(1,level*10)
    const slope = tilt/110
    byId('drink').setAttribute('d', `M0 ${y-240*slope} L480 ${y+240*slope} V480H0Z`)
    const surface = byId('surface')
    surface.setAttribute('visibility', level ? 'visible' : 'hidden')
    surface.setAttribute('transform', `translate(240 ${y}) rotate(${Math.atan(tilt/110)*180/Math.PI}) scale(1 ${Math.min(1,level*12)}) translate(-240 0)`)
    byId('percent').textContent = Math.floor(100*level+1e-9)+'%'
    if (t < 1) frame = requestAnimationFrame(draw)
    else if (fraction === 1) ignite()
  }
  frame = requestAnimationFrame(draw)
}
let previous, started
async function update() {
  try {
    const g = await (await fetch('/state')).json()
    if (started !== undefined && started !== g.Started) return location.reload()
    if (started === undefined) {
      started = g.Started
      await loadSkin()
    }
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
