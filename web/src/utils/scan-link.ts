import { onFnOSGatewayOrigin } from './gateway'

/**
 * 生成扫码短码的完整 URL。
 *
 * 为什么不能直接 `window.location.origin + '/s/' + code`：
 *
 * 1) 飞牛主站自己也占用了 /s/ 路由（它的「文件分享」），直连拼 origin 会撞上
 *    飞牛那一套，扫出来显示「无效链接 请联系分享者」（2026-12-02 实测）。
 * 2) 改成网关路径 /app/techfunway-collect/s/<code> 也不行：飞牛网关只放行
 *    已登录的 NAS 用户，队员扫码时没有登录态，接入层直接返回 `invalid token`。
 *
 * 唯一在未登录状态下可用的，是应用自己的**直连端口根路径**：
 *   http://<host>:<servicePort>/s/<code>
 * 直连端口只监听 HTTP，没有 HTTPS；双入口拆分后 `/app/techfunway-collect/` 前缀只注册在
 * 网关侧，打到直连口一律 404（2026-12-13 用同一枚短码在本机 8912 实测：根路径 200、
 * 带前缀 404）。拼错会让在飞牛里打印的整批标签队员扫不开。
 *
 * 非网关部署（本机、Docker、普通 nginx）沿用当前 origin，行为不变。
 */
export function buildScanUrl(code: string, servicePort: string): string {
  if (onFnOSGatewayOrigin() && servicePort) {
    return `http://${window.location.hostname}:${servicePort}/s/${code}`
  }
  return `${window.location.origin}${import.meta.env.BASE_URL || '/'}s/${code}`
}

// servicePort 从 /api/version 取一次就缓存，避免每张二维码都请求。
// 用原生 fetch 而不是 api/request，避免 utils 与 stores 的循环依赖。
let cachedPort = ''

export async function preloadServicePort(): Promise<string> {
  if (cachedPort) return cachedPort
  try {
    const res = await fetch(`${import.meta.env.BASE_URL || '/'}api/version`)
    const json = await res.json()
    cachedPort = String(json?.data?.servicePort || '')
  } catch {
    // 取不到就退回当前 origin（非网关环境本来就够用）
  }
  return cachedPort
}
