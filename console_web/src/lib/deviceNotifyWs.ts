import { ensureAuth } from './api'
import { getToken } from './auth'

export type DeviceNotifyMessage = {
  type: 'device_notify'
  account_id: string
  account_name: string
  callback_id: string
  device_id?: string
  posted_at: number
  received_at: number
  package_name: string
  app_label: string
  title: string
  body: string
  ticker?: string
  channel: string
  amount_hint?: string
  matched: boolean
  match_status?: string
  match_reason?: string
  raw_key: string
}

export type DeviceNotifyConnState = 'idle' | 'connecting' | 'open' | 'closed' | 'error'

function wsURL(token: string): string {
  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  return `${proto}//${window.location.host}/api/v1/console/device-notify/ws?token=${encodeURIComponent(token)}`
}

/**
 * 订阅扫码设备实时通知。返回 disconnect。
 */
export function connectDeviceNotify(opts: {
  onMessage: (msg: DeviceNotifyMessage) => void
  onState?: (state: DeviceNotifyConnState, detail?: string) => void
}): () => void {
  let closed = false
  let ws: WebSocket | null = null
  let pingTimer: ReturnType<typeof setInterval> | null = null
  let retryTimer: ReturnType<typeof setTimeout> | null = null
  let attempt = 0

  const clearTimers = () => {
    if (pingTimer) {
      clearInterval(pingTimer)
      pingTimer = null
    }
    if (retryTimer) {
      clearTimeout(retryTimer)
      retryTimer = null
    }
  }

  const scheduleRetry = () => {
    if (closed) return
    const delay = Math.min(15_000, 1_200 * 2 ** Math.min(attempt, 4))
    attempt += 1
    retryTimer = setTimeout(() => {
      void open()
    }, delay)
  }

  const open = async () => {
    if (closed) return
    opts.onState?.('connecting')
    const ok = await ensureAuth()
    const token = getToken()
    if (!ok || !token) {
      opts.onState?.('error', 'unauthorized')
      scheduleRetry()
      return
    }
    try {
      ws = new WebSocket(wsURL(token))
    } catch {
      opts.onState?.('error', 'create_failed')
      scheduleRetry()
      return
    }
    ws.onopen = () => {
      attempt = 0
      opts.onState?.('open')
      pingTimer = setInterval(() => {
        if (ws?.readyState === WebSocket.OPEN) {
          ws.send(JSON.stringify({ type: 'ping' }))
        }
      }, 25_000)
    }
    ws.onmessage = (ev) => {
      let data: unknown
      try {
        data = JSON.parse(String(ev.data))
      } catch {
        return
      }
      if (!data || typeof data !== 'object') return
      const obj = data as { type?: string }
      if (obj.type === 'device_notify') {
        opts.onMessage(data as DeviceNotifyMessage)
      }
    }
    ws.onerror = () => {
      opts.onState?.('error', 'socket_error')
    }
    ws.onclose = () => {
      clearTimers()
      ws = null
      if (!closed) {
        opts.onState?.('closed')
        scheduleRetry()
      }
    }
  }

  void open()

  return () => {
    closed = true
    clearTimers()
    try {
      ws?.close()
    } catch {
      /* ignore */
    }
    ws = null
    opts.onState?.('idle')
  }
}
