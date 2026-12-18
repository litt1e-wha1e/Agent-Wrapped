import assert from 'node:assert/strict'
import { test } from 'node:test'
import { plainKey, shortcut } from '../src/platform'

const bare = {
  ctrlKey: false,
  altKey: false,
  shiftKey: false,
  metaKey: false,
  isComposing: false,
  defaultPrevented: false,
}
const command = { ...bare, metaKey: true }
const control = { ...bare, ctrlKey: true }

test('macOS uses Command for refresh, settings and page selection', () => {
  assert.equal(shortcut({ ...command, key: 'r' }, true), 'refresh')
  assert.equal(shortcut({ ...command, key: 'R' }, true), 'refresh')
  assert.equal(shortcut({ ...command, key: ',' }, true), 'settings')
  for (let i = 1; i <= 7; i++) {
    assert.equal(shortcut({ ...command, key: String(i) }, true), i - 1)
    assert.equal(shortcut({ ...control, key: String(i) }, true), null)
  }
})

test('Windows keeps its existing Control shortcuts and F5', () => {
  assert.equal(shortcut({ ...bare, key: 'F5' }, false), 'refresh')
  assert.equal(shortcut({ ...command, key: 'r' }, false), null)
  for (let i = 1; i <= 7; i++) {
    assert.equal(shortcut({ ...control, key: String(i) }, false), i - 1)
    assert.equal(shortcut({ ...command, key: String(i) }, false), null)
  }
})

test('leave system combinations, composition and consumed events untouched', () => {
  for (const key of ['0', '8', '9', 'q', 'w', 'm', 'c', 'h', 'ArrowLeft', 'F5']) {
    assert.equal(shortcut({ ...command, key }, true), null)
  }
  for (const flag of ['shiftKey', 'altKey', 'ctrlKey', 'defaultPrevented', 'isComposing']) {
    assert.equal(shortcut({ ...command, key: 'r', [flag]: true }, true), null)
    assert.equal(shortcut({ ...command, key: '1', [flag]: true }, true), null)
  }
  assert.equal(plainKey(bare), true)
  assert.equal(plainKey(command), false)
  assert.equal(plainKey(control), false)
})
