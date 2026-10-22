import test from 'node:test'
import assert from 'node:assert/strict'
import { syncChats } from './chatSync.js'

const alice = { id: 1, name: 'Alice' }
const bob = { id: 'user-2', backendUserId: 2, name: 'Bob' }
const carol = { id: 'user-3', backendUserId: 3, name: 'Carol' }
const incoming = { id: 10, senderId: 2, recipientId: 1, text: 'While you were away', createdAt: '2026-10-22T12:00:00Z' }
const outgoing = { id: 11, senderId: 1, recipientId: 2, text: 'Reply', createdAt: '2026-10-22T12:01:00Z' }

test('registered users appear as contacts before any messages exist', () => {
  const chats = syncChats([], [bob, carol], [], alice)
  assert.deepEqual(chats.map((chat) => chat.backendUserId), [2, 3])
  assert.equal(chats[0].kind, 'dm')
  assert.equal(chats[0].messages.length, 0)
})

test('login restores both sides of a conversation and offline unread messages', () => {
  const [chat] = syncChats([], [bob], [incoming, outgoing], alice)
  assert.deepEqual(chat.messages.map((message) => message.mine), [false, true])
  assert.equal(chat.messages[0].text, incoming.text)
  assert.equal(chat.preview, 'Reply')
  assert.equal(chat.unread, 1)
  assert.equal(syncChats([], [bob], [incoming, outgoing], alice, { 'user-2': 10 })[0].unread, 0)
})

test('a newly registered contact appears on the next synchronization', () => {
  const before = syncChats([], [bob], [incoming], alice)
  const after = syncChats(before, [bob, carol], [incoming, outgoing], alice)
  assert.equal(after.length, 2)
  assert.equal(after[0].messages.length, 2)
  assert.equal(after[0].messages.filter((message) => message.id === 'm-10').length, 1)
})

test('switching accounts uses server history and excludes unrelated conversations', () => {
  const oldChats = syncChats([], [bob], [incoming, outgoing], alice)
  const unrelated = { ...incoming, id: 12, senderId: 2, recipientId: 3 }
  const [chat] = syncChats(oldChats, [{ id: 'user-1', backendUserId: 1, name: 'Alice' }],
    [incoming, outgoing, unrelated], { id: 2, name: 'Bob' })
  assert.deepEqual(chat.messages.map((message) => message.mine), [true, false])
  assert.equal(chat.messages.length, 2)
})
