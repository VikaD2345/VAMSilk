import test from 'node:test'
import assert from 'node:assert/strict'
import { syncChats } from './chatSync.js'

const alice = { id: 1, name: 'Alice' }
const bob = { id: 'user-2', backendUserId: 2, name: 'Bob', letter: 'Б', tone: 'hot' }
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
  assert.equal(chat.messages[0].letter, 'Б')
  assert.equal(chat.messages[0].tone, 'hot')
  assert.equal(chat.messages[1].letter, '')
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

test('a photo without a caption is previewed as a photo', () => {
  const photo = { id: 12, senderId: 2, recipientId: 1, text: '', imageId: 'abc.jpg', createdAt: '2026-10-22T12:02:00Z' }
  const [chat] = syncChats([], [bob], [photo], alice)
  assert.equal(chat.preview, 'Фото')
  assert.equal(chat.messages[0].imageId, 'abc.jpg')
})

test('a filename sent instead of a photo is shown as the photo', () => {
  const named = {
    id: 13,
    senderId: 2,
    recipientId: 1,
    text: 'кинул нить: 733d38ef7a7de35ef1d0fde073f537d5.jpg',
    createdAt: '2026-10-22T12:03:00Z',
  }
  const [chat] = syncChats([], [bob], [named], alice)
  assert.equal(chat.messages[0].text, '')
  assert.equal(chat.messages[0].imageId, '733d38ef7a7de35ef1d0fde073f537d5.jpg')
  assert.equal(chat.preview, 'Фото')
})

test('switching accounts uses server history and excludes unrelated conversations', () => {
  const oldChats = syncChats([], [bob], [incoming, outgoing], alice)
  const unrelated = { ...incoming, id: 12, senderId: 2, recipientId: 3 }
  const [chat] = syncChats(oldChats, [{ id: 'user-1', backendUserId: 1, name: 'Alice' }],
    [incoming, outgoing, unrelated], { id: 2, name: 'Bob' })
  assert.deepEqual(chat.messages.map((message) => message.mine), [true, false])
  assert.equal(chat.messages.length, 2)
})
