const storedImage = /^(?:кинул нить:\s*)?([a-f0-9]{32}\.(?:jpg|png|gif|webp))$/

function visibleMessage(message) {
  const text = message.text || ''
  let imageId = message.imageId || ''
  const named = text.match(storedImage)
  if (!imageId && named) imageId = named[1]
  return { text: imageId && named ? '' : text, imageId }
}

function previewText(message) {
  if (!message) return 'Ещё ни одной нити'
  const visible = visibleMessage(message)
  if (visible.text) return visible.text
  if (visible.imageId) return 'Фото'
  return 'Ещё ни одной нити'
}

export function messageTime(value) {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  return date.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' })
}

// Rebuild every personal conversation from the server, including unopened ones.
export function syncChats(previous, people, messages, user, lastRead = {}) {
  const byPerson = new Map()
  for (const message of messages) {
    if (message.senderId !== user.id && message.recipientId !== user.id) continue
    const otherId = message.senderId === user.id ? message.recipientId : message.senderId
    if (!byPerson.has(otherId)) byPerson.set(otherId, [])
    byPerson.get(otherId).push(message)
  }
  const existing = new Map(previous.map((chat) => [chat.id, chat]))
  const personal = people.map((person) => {
    const old = existing.get(person.id)
    const history = byPerson.get(person.backendUserId) || []
    const mapped = history.length
      ? history.map((message) => ({
        id: `m-${message.id}`,
        backendId: message.id,
        author: message.senderId === user.id ? user.name : person.name,
        letter: message.senderId === user.id ? '' : person.letter,
        tone: person.tone,
        mine: message.senderId === user.id,
        ...visibleMessage(message),
        time: messageTime(message.createdAt),
        status: 'sent',
      }))
      : (person.sampleMessages || []).map((message) => ({ ...message, mine: Boolean(message.mine), status: 'sent' }))
    const last = mapped.at(-1)
    return {
      ...old,
      ...person,
      kind: 'dm',
      pinned: old?.pinned || false,
      muted: old?.muted || false,
      messages: mapped,
      preview: previewText(last),
      time: last?.time || 'новый',
      unread: history.filter((message) => message.recipientId === user.id && message.id > (lastRead[person.id] || 0)).length,
      threads: history.length ? mapped.length : (person.threads || 0),
      streak: person.streak || 0,
      lastMessageId: history.at(-1)?.id || 0,
    }
  }).sort((a, b) => Number(b.pinned) - Number(a.pinned) || b.lastMessageId - a.lastMessageId)
  return [...previous.filter((chat) => chat.kind === 'group'), ...personal]
}
