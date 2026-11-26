import { createContext, useContext, useEffect, useMemo, useRef, useState } from 'react'
import { createInitialChats, nowLabel, people as designedPeople, strangers } from '../data'
import { messageTime, syncChats } from '../lib/chatSync'
import { compressPhoto } from '../lib/photo'

const AppStateContext = createContext(null)

const THEME_KEY = 'vamsilk-theme'
const SESSION_KEY = 'vamsilk-session'
const USERS_KEY = 'vamsilk-users-v2'
const CHATS_KEY = 'vamsilk-chats-v4'
const PREFS_KEY = 'vamsilk-prefs'
const SIGNALS_KEY = 'vamsilk-signals-v2'
const NOTIFY_KEY = 'vamsilk-notify'
const TOKEN_KEY = 'vamsilk-token'

function storeToken(token) {
  if (token) {
    localStorage.setItem(TOKEN_KEY, token)
    document.cookie = `vamsilk-token=${encodeURIComponent(token)}; Path=/; SameSite=Lax; Max-Age=86400`
    return
  }
  localStorage.removeItem(TOKEN_KEY)
  document.cookie = 'vamsilk-token=; Path=/; Max-Age=0'
}

storeToken(localStorage.getItem(TOKEN_KEY))

function readJson(key, fallback) {
  try {
    const raw = localStorage.getItem(key)
    return raw ? JSON.parse(raw) : fallback
  } catch {
    return fallback
  }
}

function bumpChat(list, chatId, patch) {
  const next = list.map((chat) => (chat.id === chatId ? { ...chat, ...patch } : chat))
  const group = next.find((chat) => chat.id === 'vams')
  const rest = next.filter((chat) => chat.id !== 'vams')
  const index = rest.findIndex((chat) => chat.id === chatId)
  if (index > 0 && !rest[index].pinned) {
    const [item] = rest.splice(index, 1)
    const pinCount = rest.filter((chat) => chat.pinned).length
    rest.splice(pinCount, 0, item)
  }
  const pinned = rest.filter((chat) => chat.pinned)
  const loose = rest.filter((chat) => !chat.pinned)
  return group ? [group, ...pinned, ...loose] : [...pinned, ...loose]
}

function toFrontendUser(apiUser) {
  return {
    id: apiUser.id,
    nick: apiUser.username,
    name: apiUser.displayName,
    handle: `@${apiUser.username}`,
    bio: 'Новая нить в паутине VAMSilk.',
    threads: 1,
    days: 1,
    replica: 67,
  }
}

const designByName = new Map([...designedPeople, ...strangers].map((person) => [person.name.toLowerCase(), person]))
const fallbackFreq = ['constant', 'often', 'rare']
const fallbackSpot = ['top', 'tr', 'br', 'bottom', 'bl', 'left']

function toDirectoryPerson(apiUser) {
  const tones = ['hot', 'cool']
  const name = apiUser.displayName || apiUser.username
  const design = designByName.get(name.toLowerCase())
  return {
    id: `user-${apiUser.id}`,
    backendUserId: apiUser.id,
    name,
    letter: design?.letter || name.slice(0, 1).toUpperCase(),
    tone: design?.tone || tones[apiUser.id % tones.length],
    online: Boolean(apiUser.online),
    handle: `@${apiUser.username}`,
    about: design?.about || 'Зарегистрирован в VAMSilk',
    lastSeen: apiUser.online ? 'в сети' : 'не в сети',
    threads: design?.threads || 0,
    streak: design?.streak || 0,
    freq: design?.freq || fallbackFreq[apiUser.id % fallbackFreq.length],
    spot: design?.spot || fallbackSpot[apiUser.id % fallbackSpot.length],
    sampleMessages: design?.messages || [],
  }
}

async function authRequest(path, body) {
  const response = await fetch(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })
  const data = await response.json()
  if (!response.ok) throw new Error(data.error || 'Сервер не ответил.')
  return data
}

export function AppProvider({ children }) {
  const [theme, setTheme] = useState(() => localStorage.getItem(THEME_KEY) || 'light')
  const [users, setUsers] = useState(() => readJson(USERS_KEY, []))
  const [user, setUser] = useState(() => readJson(SESSION_KEY, null))
  const [directory, setDirectory] = useState([])
  const [chats, setChats] = useState([])
  const [signals, setSignals] = useState(() => readJson(SIGNALS_KEY, []))
  const [notificationsOn, setNotificationsOn] = useState(() => readJson(NOTIFY_KEY, true))
  const [readReceipts, setReadReceipts] = useState(() => readJson(PREFS_KEY, { readReceipts: true }).readReceipts)
  const [presence, setPresence] = useState(() => readJson(PREFS_KEY, { presence: true }).presence !== false)
  const [activeChatId, setActiveChatId] = useState(null)
  const [syncError, setSyncError] = useState('')
  const activeChatRef = useRef(null)
  const lastReadRef = useRef({})
  const messageVersion = useRef(0)

  useEffect(() => {
    document.documentElement.dataset.theme = theme
    localStorage.setItem(THEME_KEY, theme)
  }, [theme])

  useEffect(() => {
    localStorage.setItem(USERS_KEY, JSON.stringify(users))
  }, [users])

  useEffect(() => {
    if (user) localStorage.setItem(SESSION_KEY, JSON.stringify(user))
    else localStorage.removeItem(SESSION_KEY)
  }, [user])

  useEffect(() => {
    localStorage.setItem(CHATS_KEY, JSON.stringify(chats))
  }, [chats])

  useEffect(() => {
    localStorage.setItem(SIGNALS_KEY, JSON.stringify(signals))
  }, [signals])

  useEffect(() => {
    localStorage.setItem(NOTIFY_KEY, JSON.stringify(notificationsOn))
  }, [notificationsOn])

  useEffect(() => {
    localStorage.setItem(PREFS_KEY, JSON.stringify({ readReceipts, presence }))
  }, [readReceipts, presence])

  // Refresh all contacts and conversations, even when their recipient was offline.
  useEffect(() => {
    const token = localStorage.getItem(TOKEN_KEY)
    if (!token || !user?.id) return
    const controller = new AbortController()
    let timer
    lastReadRef.current = readJson(`vamsilk-read-${user.id}`, {})

    async function sync() {
      const version = messageVersion.current
      try {
        const request = async (path) => {
          const response = await fetch(path, {
            headers: { Authorization: `Bearer ${token}` },
            signal: controller.signal,
          })
          if (!response.ok) throw new Error(response.status === 401
            ? 'Сессия истекла. Выйдите и войдите снова.'
            : 'Не удалось обновить контакты и сообщения.')
          const data = await response.json()
          if (!Array.isArray(data)) throw new Error('Не удалось обновить контакты и сообщения.')
          return data
        }
        const [apiUsers, messages] = await Promise.all([request('/api/users'), request('/api/messages')])
        if (controller.signal.aborted || localStorage.getItem(TOKEN_KEY) !== token) return
        // An in-flight snapshot must not overwrite a message just sent.
        if (version !== messageVersion.current) return
        const people = apiUsers.filter((person) => person.id !== user.id).map(toDirectoryPerson)
        const active = activeChatRef.current
        if (active) {
          const latest = messages.filter((message) => message.recipientId === user.id && `user-${message.senderId}` === active)
            .reduce((max, message) => Math.max(max, message.id), lastReadRef.current[active] || 0)
          lastReadRef.current = { ...lastReadRef.current, [active]: latest }
          localStorage.setItem(`vamsilk-read-${user.id}`, JSON.stringify(lastReadRef.current))
        }
        setDirectory(people)
        setChats((previous) => {
          const next = syncChats(previous, people, messages, user, lastReadRef.current)
          if (next.some((chat) => chat.id === 'vams')) return next
          const team = createInitialChats().find((chat) => chat.id === 'vams')
          return team ? [team, ...next] : next
        })
        setSyncError('')
      } catch (error) {
        if (!controller.signal.aborted) setSyncError(error.message || 'Нет связи с сервером. Повторяем подключение…')
      } finally {
        if (!controller.signal.aborted) timer = window.setTimeout(sync, 3000)
      }
    }
    sync()
    return () => {
      controller.abort()
      window.clearTimeout(timer)
    }
  }, [user?.id])

  const api = useMemo(() => {
    async function login(nick, password) {
      try {
        const data = await authRequest('/api/auth/login', { username: nick, password })
        storeToken(data.token)
        setChats([])
        setDirectory([])
        setSyncError('')
        activeChatRef.current = null
        setActiveChatId(null)
        setUser(toFrontendUser(data.user))
        return { ok: true }
      } catch (error) {
        return { ok: false, error: error.message }
      }
    }

    async function register({ nick, name, password }) {
      try {
        const data = await authRequest('/api/auth/register', { username: nick, displayName: name, password })
        storeToken(data.token)
        const next = toFrontendUser(data.user)
        setChats([])
        setDirectory([])
        setSyncError('')
        activeChatRef.current = null
        setActiveChatId(null)
        setUsers((prev) => [...prev, next])
        setUser(next)
        return { ok: true }
      } catch (error) {
        return { ok: false, error: error.message }
      }
    }

    function logout() {
      storeToken('')
      setChats([])
      setDirectory([])
      activeChatRef.current = null
      setActiveChatId(null)
      setSyncError('')
      setUser(null)
    }

    function updateProfile(patch) {
      setUser((prev) => {
        if (!prev) return prev
        const next = { ...prev, ...patch }
        setUsers((list) => list.map((item) => (item.nick === prev.nick ? next : item)))
        return next
      })
    }

    function addSignal(title, text) {
      if (!notificationsOn) return
      setSignals((prev) => [
        { id: `sig-${Date.now()}`, title, text, time: nowLabel(), unread: true },
        ...prev,
      ])
    }

    async function sendMessage(chatId, text, reply) {
      const clean = text.trim()
      const chat = chats.find((item) => item.id === chatId)
      const token = localStorage.getItem(TOKEN_KEY)
      if (!clean || !chat?.backendUserId || !token) return { ok: false, error: 'Не выбран зарегистрированный пользователь.' }
      try {
        const response = await fetch('/api/messages', {
          method: 'POST',
          headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' },
          body: JSON.stringify({ recipientId: chat.backendUserId, text: clean }),
        })
        const data = await response.json()
        if (!response.ok) throw new Error(data.error || 'Не удалось отправить сообщение.')
        if (localStorage.getItem(TOKEN_KEY) !== token) return { ok: false, error: 'Сессия изменилась.' }
        messageVersion.current += 1
        const mine = {
          id: `m-${data.id}`,
          backendId: data.id,
          author: user?.name || 'Я',
          mine: true,
          text: data.text,
          time: messageTime(data.createdAt),
          status: 'sent',
          meta: 'сохранено в базе',
          replyTo: reply ? { author: reply.author, text: reply.text } : null,
        }
        setChats((prev) => prev.map((item) => (item.id === chatId ? {
          ...item,
          messages: [...item.messages.filter((message) => message.id !== mine.id), mine],
          lastMessageId: data.id,
          preview: mine.text,
          time: mine.time,
        } : item)))
        return { ok: true }
      } catch (error) {
        return { ok: false, error: error.message }
      }
    }

    async function sendPhoto(chatId, file) {
      const chat = chats.find((item) => item.id === chatId)
      const token = localStorage.getItem(TOKEN_KEY)
      if (!chat?.backendUserId || !token) return { ok: false, error: 'Не выбран зарегистрированный пользователь.' }
      try {
        const photo = await compressPhoto(file)
        const body = new FormData()
        body.append('recipientId', String(chat.backendUserId))
        body.append('photo', photo, 'photo.jpg')
        const response = await fetch('/api/messages', {
          method: 'POST',
          headers: { Authorization: `Bearer ${token}` },
          body,
        })
        const data = await response.json()
        if (!response.ok) throw new Error(data.error || 'Не удалось отправить фото.')
        if (localStorage.getItem(TOKEN_KEY) !== token) return { ok: false, error: 'Сессия изменилась.' }
        messageVersion.current += 1
        const mine = {
          id: `m-${data.id}`,
          backendId: data.id,
          author: user?.name || 'Я',
          mine: true,
          text: data.text || '',
          imageId: data.imageId,
          time: messageTime(data.createdAt),
          status: 'sent',
          meta: 'сохранено в базе',
        }
        setChats((prev) => prev.map((item) => (item.id === chatId ? {
          ...item,
          messages: [...item.messages.filter((message) => message.id !== mine.id), mine],
          lastMessageId: data.id,
          preview: mine.text || 'Фото',
          time: mine.time,
        } : item)))
        return { ok: true }
      } catch (error) {
        return { ok: false, error: error.message }
      }
    }

    function markChatRead(chatId) {
      activeChatRef.current = chatId
      setActiveChatId(chatId)
      const chat = chats.find((item) => item.id === chatId)
      if (chat && user?.id) {
        const latest = chat.messages.filter((message) => !message.mine)
          .reduce((max, message) => Math.max(max, message.backendId || 0), lastReadRef.current[chatId] || 0)
        lastReadRef.current = { ...lastReadRef.current, [chatId]: latest }
        localStorage.setItem(`vamsilk-read-${user.id}`, JSON.stringify(lastReadRef.current))
      }
      setChats((prev) => prev.map((chat) => (chat.id === chatId ? { ...chat, unread: 0 } : chat)))
    }

    function chatFromPerson(person) {
      return {
        id: person.id,
        kind: 'dm',
        name: person.name,
        letter: person.letter,
        tone: person.tone,
        online: person.online,
        typing: false,
        preview: 'Ещё ни одной нити',
        time: 'новый',
        unread: 0,
        messages: [],
        handle: person.handle,
        lastSeen: person.lastSeen || (person.online ? 'на нити' : 'давно'),
        about: person.about,
        threads: person.threads,
        streak: person.streak,
        freq: person.freq,
        backendUserId: person.backendUserId,
        pinned: false,
        muted: false,
      }
    }

    function addContact(personId) {
      const person = directory.find((item) => item.id === personId)
      if (!person) return null
      const existing = chats.find((chat) => chat.id === personId)
      if (existing) return existing.id
      const chat = chatFromPerson(person)
      setChats((prev) => {
        if (prev.some((item) => item.id === personId)) return prev
        const group = prev.find((item) => item.id === 'vams')
        const rest = prev.filter((item) => item.id !== 'vams')
        const pinned = rest.filter((item) => item.pinned)
        const loose = rest.filter((item) => !item.pinned)
        return group ? [group, ...pinned, chat, ...loose] : [chat, ...pinned, ...loose]
      })
      addSignal(person.name, 'Новая нить легла в контакты')
      return person.id
    }

    function deleteMessage(chatId, messageId) {
      setChats((prev) =>
        prev.map((chat) => {
          if (chat.id !== chatId) return chat
          const messages = chat.messages.filter((item) => item.id !== messageId)
          const last = messages[messages.length - 1]
          return {
            ...chat,
            messages,
            preview: last ? last.text : 'Ещё ни одной нити',
            time: last ? last.time : chat.time,
          }
        }),
      )
    }

    function togglePin(chatId) {
      setChats((prev) => bumpChat(prev.map((chat) => (chat.id === chatId ? { ...chat, pinned: !chat.pinned } : chat)), chatId, {}))
    }

    function toggleMute(chatId) {
      setChats((prev) => prev.map((chat) => (chat.id === chatId ? { ...chat, muted: !chat.muted } : chat)))
    }

    function removeChat(chatId) {
      if (chatId === 'vams') return
      setChats((prev) => prev.filter((chat) => chat.id !== chatId))
      if (activeChatId === chatId) setActiveChatId(null)
    }

    function createGroup(name, memberIds) {
      const members = (memberIds || [])
        .map((id) => chats.find((chat) => chat.id === id && chat.kind === 'dm'))
        .filter(Boolean)
      if (members.length < 2) return null
      const title = (name || '').trim() || members.map((item) => item.name).slice(0, 3).join(', ')
      const id = `g-${Date.now()}`
      const chat = {
        id,
        kind: 'group',
        name: title,
        letter: title.slice(0, 1).toUpperCase(),
        tone: 'cool',
        online: true,
        typing: false,
        preview: `${members.length} на нити`,
        time: 'новый',
        unread: 0,
        messages: [],
        members: members.map((item) => ({ id: item.id, name: item.name, letter: item.letter, tone: item.tone })),
        about: members.map((item) => item.name).join(', '),
        pinned: false,
        muted: false,
      }
      setChats((prev) => {
        const group = prev.find((item) => item.id === 'vams')
        const rest = prev.filter((item) => item.id !== 'vams')
        return group ? [group, chat, ...rest] : [chat, ...rest]
      })
      addSignal(title, 'Группа сплетена из контактов')
      return id
    }

    function openOrCreateChat(nick) {
      const clean = nick.trim()
      if (!clean) return null
      const found = chats.find((chat) => chat.name.toLowerCase() === clean.toLowerCase())
      if (found) return found.id
      const id = `c-${Date.now()}`
      const chat = {
        id,
        kind: 'dm',
        name: clean,
        letter: clean.slice(0, 1).toUpperCase(),
        tone: 'hot',
        online: false,
        typing: false,
        preview: 'Ещё ни одной нити',
        time: 'новый',
        unread: 0,
        messages: [],
      }
      setChats((prev) => {
        const group = prev.find((item) => item.id === 'vams')
        const rest = prev.filter((item) => item.id !== 'vams')
        return group ? [group, chat, ...rest] : [chat, ...rest]
      })
      return id
    }

    function markSignalsRead() {
      setSignals((prev) => prev.map((item) => ({ ...item, unread: false })))
    }

    return {
      theme,
      setTheme,
      user,
      chats,
      signals,
      notificationsOn,
      setNotificationsOn,
      readReceipts,
      setReadReceipts,
      presence,
      setPresence,
      activeChatId,
      login,
      register,
      logout,
      updateProfile,
      directory,
      sendMessage,
      sendPhoto,
      syncError,
      markChatRead,
      openOrCreateChat,
      addContact,
      createGroup,
      deleteMessage,
      togglePin,
      toggleMute,
      removeChat,
      markSignalsRead,
    }
  }, [theme, users, user, chats, signals, notificationsOn, readReceipts, presence, activeChatId, directory, syncError])

  return <AppStateContext.Provider value={api}>{children}</AppStateContext.Provider>
}

export function useApp() {
  const value = useContext(AppStateContext)
  if (!value) throw new Error('useApp must be used inside AppProvider')
  return value
}
