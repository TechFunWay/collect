// copyText 复制文本到剪贴板，兼容非 HTTPS 访问。
//
// navigator.clipboard 只在安全上下文（HTTPS 或 localhost）里可用；飞牛网关域与
// 局域网 http:// 访问时它是 undefined，原来的 navigator.clipboard?.writeText 会静默
// 什么都不做，用户点「复制」毫无反应。这里补一条 textarea + execCommand 的降级路径。
//
// 返回是否复制成功，调用方据此给提示（失败要告诉用户手动复制，不能假装成功）。
export async function copyText(text: string): Promise<boolean> {
  if (!text) return false

  // 首选异步剪贴板（HTTPS / localhost）
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text)
      return true
    } catch {
      // 权限被拒或非安全上下文，落到下面的降级路径
    }
  }

  // 降级：临时 textarea + execCommand('copy')
  try {
    const ta = document.createElement('textarea')
    ta.value = text
    // 移出可视区但仍可聚焦；readonly 避免移动端弹软键盘
    ta.setAttribute('readonly', '')
    ta.style.position = 'fixed'
    ta.style.top = '0'
    ta.style.left = '0'
    ta.style.width = '1px'
    ta.style.height = '1px'
    ta.style.padding = '0'
    ta.style.border = 'none'
    ta.style.outline = 'none'
    ta.style.boxShadow = 'none'
    ta.style.background = 'transparent'
    ta.style.opacity = '0'
    document.body.appendChild(ta)

    // iOS 需要显式设置选区，否则 execCommand 复制到的是空内容
    const selection = document.getSelection()
    const savedRange = selection && selection.rangeCount > 0 ? selection.getRangeAt(0) : null
    ta.select()
    ta.setSelectionRange(0, ta.value.length)

    const ok = document.execCommand('copy')

    // 还原用户原来的选区，避免影响后续操作
    if (savedRange && selection) {
      selection.removeAllRanges()
      selection.addRange(savedRange)
    }
    document.body.removeChild(ta)
    return ok
  } catch {
    return false
  }
}
