import { onBeforeUnmount, ref } from 'vue'
import { onFnOSGatewayOrigin } from './gateway'

/**
 * 实时通道（SSE）连接，直连与飞牛网关两个入口共用。
 *
 * 为什么不能只按「有没有自己的 JWT」判断是否连接：
 * 网关域下前端**故意不存自己的令牌**（鉴权走网关注入的身份 + HttpOnly 会话 cookie），
 * 以前 `if (!authStore.token) return` 会让网关入口根本不发这个请求，
 * 页面一直显示「实时连接未建立」，用户以为实时刷新坏了（2026-12-13 实机验收发现）。
 *
 * 顺带解决两件事：
 * - 网关域不带 Authorization：飞牛接入层会把它当自己的会话令牌，认不出就回 `invalid token`；
 * - 断流自动重连：网络抖动、NAS 空闲回收、笔记本休眠后都会断，以前断了就再也不连（徽标一直灰）。
 */
export interface RealtimeEvent {
  type?: string
  data?: { collection_id?: number } & Record<string, unknown>
}

export function useRealtime(handler: (event: RealtimeEvent) => void, getToken: () => string) {
  const live = ref(false)
  let abort: AbortController | null = null
  let timer: number | null = null
  let delay = 1000
  let stopped = false

  function scheduleRetry() {
    if (stopped) return
    if (timer) window.clearTimeout(timer)
    timer = window.setTimeout(() => {
      timer = null
      void connect()
    }, delay)
    // 指数退避，上限 30 秒；连上后重置为 1 秒
    delay = Math.min(delay * 2, 30000)
  }

  async function connect() {
    if (stopped) return
    const gateway = onFnOSGatewayOrigin()
    const token = getToken()
    if (!gateway && !token) return

    abort = new AbortController()
    const headers: Record<string, string> = { Accept: 'text/event-stream' }
    if (!gateway && token) headers.Authorization = `Bearer ${token}`

    try {
      const res = await fetch(`${import.meta.env.BASE_URL || '/'}api/realtime`, {
        headers,
        signal: abort.signal,
        credentials: 'include',
      })
      if (!res.ok || !res.body) {
        live.value = false
        scheduleRetry()
        return
      }
      live.value = true
      delay = 1000
      const reader = res.body.getReader()
      const decoder = new TextDecoder()
      let buf = ''
      for (;;) {
        const { done, value } = await reader.read()
        if (done) break
        buf += decoder.decode(value, { stream: true })
        let idx = buf.indexOf('\n\n')
        while (idx >= 0) {
          const frame = buf.slice(0, idx)
          buf = buf.slice(idx + 2)
          const dataLine = frame.split('\n').find((line) => line.startsWith('data: '))
          if (dataLine) {
            try {
              handler(JSON.parse(dataLine.slice(6)) as RealtimeEvent)
            } catch {
              /* 忽略无法解析的帧 */
            }
          }
          idx = buf.indexOf('\n\n')
        }
      }
      live.value = false
      scheduleRetry()
    } catch {
      // abort 造成的异常属正常停止，不再重连
      live.value = false
      if (!stopped) scheduleRetry()
    }
  }

  function start() {
    stopped = false
    void connect()
  }

  function stop() {
    stopped = true
    if (timer) {
      window.clearTimeout(timer)
      timer = null
    }
    abort?.abort()
    abort = null
    live.value = false
  }

  onBeforeUnmount(stop)

  return { live, start, stop }
}
