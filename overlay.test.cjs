const test = require('node:test')
const assert = require('node:assert/strict')
const vm = require('node:vm')
const fs = require('node:fs')

test('Animated fill follows donations and reset', async () => {
  const nodes = {}
  let state, draw, poll
  let bursts = 0
  const context = {
    document: {getElementById(id) {
      return nodes[id] ??= {
        setAttribute(k,v) {this[k]=v}, removeAttribute(){}, getComputedTextLength(){return 0},
        classList:{remove(){},add(name){if (id==='flames' && name==='burn') bursts++}}, getBoundingClientRect(){}
      }
    }},
    performance:{now:()=>0}, requestAnimationFrame(fn){draw=fn}, cancelAnimationFrame(){},
    setTimeout(fn){poll=fn}, fetch:async url=>({json:()=>url==='/skin' ? [] : state})
  }
  state = {Started:1,Start:10000,Step:1000,Done:0,Balance:5000}
  await vm.runInNewContext(fs.readFileSync('web/overlay.js','utf8'),context)
  draw(200)
  assert.match(nodes.percent.textContent,/^[1-4]?\d%$/)
  draw(1100)
  assert.equal(nodes.percent.textContent,'50%')
  assert.equal(bursts,0)
  assert.equal(nodes.drink.d,'M0 221 L480 221 V480H0Z')
  state.Shows=[{Cap:10000,Until:5000,Shots:3}]
  await poll()
  draw(1100)
  assert.equal(nodes.percent.textContent,'100%')
  assert.equal(nodes.message.textContent,'MULTISHOT ×3')
  assert.equal(bursts,1)
  await poll()
  assert.equal(bursts,1)
  state.Shows=[{Cap:13000,Until:10000,Shots:1}]
  await poll()
  assert.equal(nodes.message.textContent,'SHOT!')
  assert.equal(bursts,2)
  state = {...state,Shows:[],Done:4,Balance:0}
  await poll()
  draw(1100)
  assert.equal(nodes.surface.visibility,'hidden')
  assert.equal(nodes.percent.textContent,'0%')
})

test('Custom PNG frames share 1.5 seconds and reload after server restart', async () => {
  const images = []
  let poll, reloads = 0
  const state = {Started:1,Start:10000,Step:1000,Done:0,Balance:0}
  const files = ['fire-001.png','fire-002.png']
  const context = {
    document:{getElementById(id) {
      if (id === 'frames') return {append(image){images.push(image)}}
      return {removeAttribute(){},getComputedTextLength(){return 0},classList:{remove(){}}}
    }},
    Image:class {
      async decode() {}
      animate(keyframes,timing) {this.timing=timing}
    },
    location:{reload(){reloads++}},
    fetch:async url=>({json:()=>url==='/skin' ? files : state}),
    setTimeout(fn){poll=fn}
  }
  vm.createContext(context)
  await vm.runInContext(fs.readFileSync('web/overlay.js','utf8'),context)
  vm.runInContext('ignite()',context)
  assert.deepEqual(images.map(image=>[image.src,image.timing.delay,image.timing.duration]),[
    ['/skin/fire-001.png',0,750],
    ['/skin/fire-002.png',750,750]
  ])
  state.Started++
  await poll()
  assert.equal(reloads,1)
})
