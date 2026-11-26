import test from 'node:test'
import assert from 'node:assert/strict'
import { randomUUID } from 'node:crypto'
import { execFileSync } from 'node:child_process'

// Run against the local Compose stack: node --test tests/messaging.integration.test.js
test('messages survive login and are visible only to participants', async () => {
  const base = 'http://localhost:8080'
  const created = []
  const password = randomUUID()
  async function request(path, { token, body, status = 200 } = {}) {
    const response = await fetch(base + path, {
      method: body ? 'POST' : 'GET',
      headers: { 'Content-Type': 'application/json', ...(token ? { Authorization: `Bearer ${token}` } : {}) },
      ...(body ? { body: JSON.stringify(body) } : {}),
    })
    assert.equal(response.status, status, `${path}: ${response.status}`)
    return response.json()
  }
  try {
    for (let i = 0; i < 3; i++) {
      const account = await request('/api/auth/register', {
        body: { username: `test_${randomUUID()}`, displayName: `Messaging test ${i}`, password }, status: 201,
      })
      created.push(account)
    }
    const [alice, bob, carol] = created
    const users = await request('/api/users', { token: alice.token })
    assert.ok(users.some((user) => user.id === bob.user.id))
    const sent = await request('/api/messages', {
      token: alice.token, body: { recipientId: bob.user.id, text: 'Offline message' }, status: 201,
    })
    const login = await request('/api/auth/login', {
      body: { username: bob.user.username, password }, status: 201,
    })
    const inbox = await request('/api/messages', { token: login.token })
    assert.ok(inbox.some((message) => message.id === sent.id && message.text === 'Offline message'))
    await request('/api/messages', { token: bob.token, body: { recipientId: alice.user.id, text: 'Reply' }, status: 201 })
    const history = await request(`/api/messages?with=${bob.user.id}`, { token: alice.token })
    assert.deepEqual(history.map((message) => message.text), ['Offline message', 'Reply'])
    assert.deepEqual(await request(`/api/messages?with=${alice.user.id}`, { token: alice.token }), [])
    assert.deepEqual(await request('/api/messages', { token: carol.token }), [])
    assert.deepEqual(await request(`/api/messages?with=${alice.user.id}`, { token: carol.token }), [])
    await request('/api/messages', { status: 401 })
    await request('/api/messages?with=invalid', { token: alice.token, status: 400 })
  } finally {
    const ids = created.map(({ user }) => user.id).filter(Number.isSafeInteger)
    if (ids.length) {
      const list = ids.join(',')
      execFileSync('docker', ['compose', 'exec', '-T', 'db', 'psql', '-U', 'vamsilk', '-d', 'vamsilk_messages',
        '-v', 'ON_ERROR_STOP=1', '-c', `DELETE FROM messages WHERE sender_id IN (${list}) OR recipient_id IN (${list});`])
      execFileSync('docker', ['compose', 'exec', '-T', 'db', 'psql', '-U', 'vamsilk', '-d', 'vamsilk_auth',
        '-v', 'ON_ERROR_STOP=1', '-c', `DELETE FROM users WHERE id IN (${list});`])
    }
  }
})
