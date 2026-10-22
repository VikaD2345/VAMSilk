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
    const mapped = history.map((message) => ({
      id: `m-${message.id}`,
      backendId: message.id,
      author: message.senderId === user.id ? user.name : person.name,
      mine: message.senderId === user.id,
      text: message.text,
      time: messageTime(message.createdAt),
      status: 'sent',
    }))
    const last = mapped.at(-1)
    return {
      ...old,
      ...person,
      kind: 'dm',
      pinned: old?.pinned || false,
      muted: old?.muted || false,
      messages: mapped,
      preview: last?.text || 'Ещё ни одного сообщения',
      time: last?.time || 'новый',
      unread: history.filter((message) => message.recipientId === user.id && message.id > (lastRead[person.id] || 0)).length,
      threads: mapped.length,
      lastMessageId: history.at(-1)?.id || 0,
    }
  }).sort((a, b) => Number(b.pinned) - Number(a.pinned) || b.lastMessageId - a.lastMessageId)
  return [...previous.filter((chat) => chat.kind === 'group'), ...personal]
}
