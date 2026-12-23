const test = require('node:test')
const assert = require('node:assert/strict')
const vm = require('node:vm')
const fs = require('node:fs')

test('Animated fill follows donations and reset', async () => {
  const nodes = {}
  let state, draw, poll
  const context = {
    document: {getElementById(id) {
      return nodes[id] ??= {
        setAttribute(k,v) {this[k]=v}, removeAttribute(){}, getComputedTextLength(){return 0},
        classList:{remove(){},add(){}}, getBoundingClientRect(){}
      }
    }},
    performance:{now:()=>0}, requestAnimationFrame(fn){draw=fn}, cancelAnimationFrame(){},
    setTimeout(fn){poll=fn}, fetch:async()=>({json:()=>state})
  }
  state = {Start:10000,Step:1000,Done:0,Balance:5000}
  await vm.runInNewContext(fs.readFileSync('web/overlay.js','utf8'),context)
  draw(200)
  assert.match(nodes.percent.textContent,/^[1-4]?\d%$/)
  draw(1100)
  assert.equal(nodes.percent.textContent,'50%')
  assert.equal(nodes.drink.d,'M130 221 L350 221 V330H130Z')
  state.Shows=[{Cap:10000,Until:5000,Shots:3}]
  await poll()
  draw(1100)
  assert.equal(nodes.percent.textContent,'100%')
  assert.equal(nodes.message.textContent,'MULTISHOT ×3')
  state = {...state,Shows:[],Done:3,Balance:0}
  await poll()
  draw(1100)
  assert.equal(nodes.surface.visibility,'hidden')
  assert.equal(nodes.percent.textContent,'0%')
})
