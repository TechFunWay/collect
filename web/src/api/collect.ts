import request from './request'

// ---- 类型定义（与后端 server/collect 的 JSON 协议一一对应）----

export type FieldType =
  | 'text'
  | 'textarea'
  | 'number'
  | 'date'
  | 'select'
  | 'multiselect'
  | 'file'
  | 'phone'
  | 'idcard'

export interface CollectField {
  key: string
  label: string
  type: FieldType
  required?: boolean
  placeholder?: string
  options?: string[]
  max_files?: number
  /** 填写页预填的默认值（附件字段不支持） */
  default_value?: string
  /** 标记为扫码维度字段：取值由二维码短码决定，一个表单可有多维度 */
  dimension?: boolean
  /** 扫码进入时该维度字段是否只读，默认锁定 */
  lock_on_scan?: boolean
  /** 关联的数据集 id。非 0 时选项由数据集提供（保存时快照进 options） */
  dataset_id?: number
}

/** 数据集：可复用的选项库，供单选/多选字段关联 */
export interface Dataset {
  id: number
  name: string
  note: string
  item_count: number
  usage_count: number
  created_at: string
  updated_at: string
}

export interface DatasetDetail extends Dataset {
  items: string[]
}

/** 维度组合：一个表单下若干维度字段的取值组合，对应一张短码二维码 */
export interface CollectUnit {
  id: number
  collection_id: number
  code: string
  label: string
  status: 'active' | 'disabled'
  values?: Record<string, unknown>
  submit_count?: number
  created_at: string
  updated_at: string
}

export type DedupStrategy = 'allow' | 'reject' | 'overwrite'

export type RecordStatus = 'pending' | 'valid' | 'invalid'

export const RECORD_STATUS_LABELS: Record<RecordStatus, string> = {
  pending: '待审',
  valid: '有效',
  invalid: '无效',
}

export interface Collection {
  id: number
  token: string
  title: string
  description: string
  status: 'open' | 'closed'
  deadline: string | null
  allow_edit: boolean
  /** 提交后是否需要组织者审核；关闭时新提交直接算「有效」 */
  require_review: boolean
  dedup_field: string
  dedup_strategy: DedupStrategy
  /** 判重范围：空=全表判重；unit=按维度组合分别判重 */
  dedup_scope?: '' | 'unit'
  /** 按天判重：同一组合每天只允许一条 */
  dedup_daily?: boolean
  after_message: string
  response_count: number
  fields?: CollectField[]
  created_at: string
  updated_at: string
  /** 分享链接基址（服务端算）：网关域上是应用直连地址，队员没有 NAS 账号也打得开 */
  share_base?: string
}

export interface AttachmentInfo {
  id: number
  field_key: string
  name: string
  size: number
}

export interface ResponseItem {
  id: number
  values: Record<string, unknown>
  attachments: AttachmentInfo[]
  dedup_value: string
  edit_code: string
  submitter_ip: string
  submitted_at: string
  updated_at: string
  status: RecordStatus
  review_note: string
}

export interface RecordItem extends ResponseItem {
  collection_id: number
  collection_title: string
  fields: CollectField[]
}

/** 记录排序字段（与后端白名单一致） */
export type RecordSortField = 'submitted' | 'updated' | 'status' | 'collection'
export type RecordSortOrder = 'asc' | 'desc'

export interface RecordQuery {
  collection_id?: number | string
  status?: RecordStatus | ''
  q?: string
  /** 排序字段，与后端白名单一致 */
  sort?: RecordSortField
  /** 排序方向 */
  order?: RecordSortOrder
  page?: number
  pageSize?: number
}

export interface RecordListResult {
  items: RecordItem[]
  total: number
  page: number
  pageSize: number
  status_counts: Record<RecordStatus, number>
}

export type RecycleItemType = 'collection' | 'record'

export interface RecycleItem {
  id: number
  type: RecycleItemType
  title: string
  subtitle: string
  deleted_at: string
  response_count: number
  collection_id: number
}

export interface RecycleBinResult {
  items: RecycleItem[]
  total: number
  page: number
  pageSize: number
  retention_days: number
}

export interface DashboardStats {
  total_collections: number
  total_records: number
  status_counts: Record<RecordStatus, number>
  collections: Array<{
    id: number
    title: string
    status: string
    response_count: number
  }>
  trend: Array<{
    date: string
    count: number
  }>
}

export interface AutoExportSettings {
  enabled: boolean
  time: string
  days: number[]
  scope: 'month' | 'all'
  keep_days: number
  email_enabled: boolean
  mail: {
    provider: 'qq' | '163' | 'gmail' | 'custom'
    from_address: string
    from_name: string
    to_address: string
    host: string
    port: number | string
    configured: boolean
  }
  last_export_at: string
  last_export_status: string
  last_export_error: string
}

export interface ExportTask {
  id: number
  kind: 'manual' | 'scheduled' | 'test'
  status: 'running' | 'success' | 'failed'
  file_name: string
  record_count: number
  email_status: 'disabled' | 'sending' | 'sent' | 'failed'
  error: string
  created_at: string
  updated_at: string
}

export interface ExportHistoryResult {
  items: ExportTask[]
  total: number
  page: number
  pageSize: number
}

export interface FileRef {
  key: string
  name: string
  size: number
}

export interface PublicForm {
  title: string
  description: string
  fields: CollectField[]
  status: 'open' | 'closed' | 'expired'
  deadline: string | null
  allow_edit: boolean
  /** 是否需要审核：关掉时提交即为「有效」，码只用于查看 */
  require_review: boolean
  after_message: string
}

// ---- 组织者接口 ----

export function listCollections() {
  return request.get('/api/collect/collections')
}

export function getCollection(id: number | string) {
  return request.get(`/api/collect/collections/${id}`)
}

export interface CollectionPayload {
  title: string
  description: string
  fields: CollectField[]
  deadline: string | null
  allow_edit: boolean
  require_review: boolean
  dedup_field: string
  dedup_strategy: DedupStrategy
  dedup_scope?: '' | 'unit'
  dedup_daily?: boolean
  after_message?: string
}

export function createCollection(payload: CollectionPayload) {
  return request.post('/api/collect/collections', payload)
}

export function updateCollection(id: number | string, payload: Partial<CollectionPayload> & { status?: string }) {
  return request.put(`/api/collect/collections/${id}`, payload)
}

/** 复制搜集：结构设置照抄，不带任何提交明细 */
export function copyCollection(id: number | string) {
  return request.post(`/api/collect/collections/${id}/copy`)
}

export function deleteCollection(id: number) {
  return request.delete(`/api/collect/collections/${id}`)
}

// ---- 数据集（可复用的选项库）----

export function listDatasets(params: { page?: number; page_size?: number; q?: string } = {}) {
  return request.get('/api/collect/datasets', { params })
}

export function getDataset(id: number | string) {
  return request.get(`/api/collect/datasets/${id}`)
}

export function createDataset(payload: { name: string; note?: string; items?: string[]; text?: string }) {
  return request.post('/api/collect/datasets', payload)
}

export function updateDataset(id: number | string, payload: { name?: string; note?: string; items?: string[]; text?: string }) {
  return request.put(`/api/collect/datasets/${id}`, payload)
}

export function deleteDataset(id: number | string) {
  return request.delete(`/api/collect/datasets/${id}`)
}

export function importDatasetItems(id: number | string, text: string) {
  return request.post(`/api/collect/datasets/${id}/import`, { text })
}

/** 数据集条目（独立表后每条有稳定 id） */
export interface DatasetItemRow {
  id: number
  dataset_id: number
  value: string
  sort_order: number
}

export function listDatasetItems(id: number | string, params: { page?: number; page_size?: number; q?: string } = {}) {
  return request.get(`/api/collect/datasets/${id}/items`, { params })
}

export function createDatasetItem(id: number | string, value: string) {
  return request.post(`/api/collect/datasets/${id}/items`, { value })
}

export function updateDatasetItem(id: number | string, itemId: number, value: string) {
  return request.put(`/api/collect/datasets/${id}/items/${itemId}`, { value })
}

export function deleteDatasetItem(id: number | string, itemId: number) {
  return request.delete(`/api/collect/datasets/${id}/items/${itemId}`)
}

/** 反查：哪些表单引用了这个数据集 */
export function getDatasetUsage(id: number | string) {
  return request.get(`/api/collect/datasets/${id}/usage`)
}

/** 解析上传的 Excel/CSV，返回表头与预览行（不写库） */
export function previewDatasetImport(id: number | string, file: File) {
  const fd = new FormData()
  fd.append('file', file)
  return request.post(`/api/collect/datasets/${id}/import/preview`, fd, {
    headers: { 'Content-Type': 'multipart/form-data' },
  })
}

/** 按选定列把文件内容写入数据集；mode=replace 会清空原有条目 */
export function importDatasetFile(
  id: number | string,
  file: File,
  opts: { column: number; skipHeader: boolean; mode: 'append' | 'replace' },
) {
  const fd = new FormData()
  fd.append('file', file)
  fd.append('column', String(opts.column))
  fd.append('skip_header', opts.skipHeader ? 'true' : 'false')
  fd.append('mode', opts.mode)
  return request.post(`/api/collect/datasets/${id}/import/file`, fd, {
    headers: { 'Content-Type': 'multipart/form-data' },
  })
}

// ---- 维度组合（扫码二维码背后的产品/车间等组合）----

export function listUnits(collId: number | string, params: { page?: number; page_size?: number; q?: string; status?: string }) {
  return request.get(`/api/collect/collections/${collId}/units`, { params })
}

export function createUnit(collId: number | string, payload: { values: Record<string, unknown>; label?: string }) {
  return request.post(`/api/collect/collections/${collId}/units`, payload)
}

export function updateUnit(collId: number | string, unitId: number, payload: { values?: Record<string, unknown>; label?: string; status?: string }) {
  return request.put(`/api/collect/collections/${collId}/units/${unitId}`, payload)
}

export function deleteUnit(collId: number | string, unitId: number) {
  return request.delete(`/api/collect/collections/${collId}/units/${unitId}`)
}

export function importUnits(collId: number | string, text: string) {
  return request.post(`/api/collect/collections/${collId}/units/import`, { text })
}

export function getUnitStats(collId: number | string) {
  return request.get(`/api/collect/collections/${collId}/units/stats`)
}

/** 从数据集一键生成维度组合：fields 与 datasetIds 一一对应，多组取笛卡尔积 */
export function generateUnitsFromDatasets(collId: number | string, fields: string[], datasetIds: number[]) {
  return request.post(`/api/collect/collections/${collId}/units/generate`, {
    fields,
    dataset_ids: datasetIds,
  })
}

/** 扫码短码：公开接口，不需要登录 */
export function getScanForm(code: string) {
  return request.get(`/api/collect/scan/${code}`)
}

export function submitScanForm(code: string, values: Record<string, unknown>) {
  return request.post(`/api/collect/scan/${code}`, { values })
}

export function getScanMine(code: string, editCode: string) {
  return request.get(`/api/collect/scan/${code}/mine`, { params: { code: editCode } })
}

export function updateScanMine(code: string, editCode: string, values: Record<string, unknown>) {
  return request.put(`/api/collect/scan/${code}/mine?code=${encodeURIComponent(editCode)}`, { values })
}

export function resetToken(id: number) {
  return request.post(`/api/collect/collections/${id}/reset-token`)
}

export function listResponses(
  id: number | string,
  page = 1,
  pageSize = 20,
  q = '',
  status: RecordStatus | '' = '',
  sort: RecordSortField = 'submitted',
  order: RecordSortOrder = 'desc',
) {
  return request.get(`/api/collect/collections/${id}/responses`, {
    params: {
      page,
      pageSize,
      ...(q.trim() ? { q: q.trim() } : {}),
      ...(status ? { status } : {}),
      sort,
      order,
    },
  })
}

export function listRecords(query: RecordQuery = {}) {
  return request.get('/api/collect/records', { params: query })
}

export function updateRecordStatuses(ids: number[], status: RecordStatus, note = '') {
  return request.patch('/api/collect/records/status', { ids, status, note })
}

export function listRecycleBin(query: { type?: RecycleItemType | 'all'; page?: number; pageSize?: number } = {}) {
  return request.get('/api/collect/recycle-bin', { params: query })
}

export function getDashboardStats() {
  return request.get('/api/collect/dashboard')
}

export function getAutoExportSettings() {
  return request.get('/api/collect/export/settings')
}

export function saveAutoExportSettings(data: Record<string, unknown>) {
  return request.put('/api/collect/export/settings', data)
}

export function runAutoExport() {
  return request.post('/api/collect/export/run')
}

export function testAutoExportMail() {
  return request.post('/api/collect/export/test-mail')
}

export function getExportHistory(query: { page?: number; pageSize?: number } = {}) {
  return request.get('/api/collect/export/history', { params: query })
}

export async function downloadRecordsExcel(query: Omit<RecordQuery, 'page' | 'pageSize'> = {}) {
  const res = await request.get('/api/collect/records/export', {
    params: { ...query, format: 'xlsx' },
    responseType: 'blob',
  })
  const disposition = res.headers['content-disposition'] || ''
  const encoded = /filename\*\s*=\s*UTF-8''([^;]+)/i.exec(disposition)
  const quoted = /filename\s*=\s*"([^"]+)"/i.exec(disposition)
  const filename = encoded ? decodeURIComponent(encoded[1].trim()) : (quoted?.[1] || '搜集记录.xlsx')
  const url = URL.createObjectURL(res.data)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(url)
}

export function restoreRecycleItem(type: RecycleItemType, id: number) {
  return request.post('/api/collect/recycle-bin/restore', { type, id })
}

export function deleteRecycleItem(type: RecycleItemType, id: number) {
  return request.delete(`/api/collect/recycle-bin/${type}/${id}`)
}

export function exportRecordsData(query: Omit<RecordQuery, 'page' | 'pageSize'> = {}) {
  return request.get('/api/collect/records/export', { params: { ...query, format: 'json' } })
}

function filenameFromDisposition(disposition: string, fallback: string): string {
  // 优先使用 RFC 5987 的 filename*，避免浏览器把中文 filename 按 Latin-1 解读。
  const encoded = /filename\*\s*=\s*UTF-8''([^;]+)/i.exec(disposition)
  if (encoded) {
    try {
      return decodeURIComponent(encoded[1].trim())
    } catch {
      // 编码异常时退回普通 filename。
    }
  }
  const quoted = /filename\s*=\s*"([^"]+)"/i.exec(disposition)
  if (quoted) return quoted[1]
  const plain = /filename\s*=\s*([^;]+)/i.exec(disposition)
  return plain ? plain[1].trim() : fallback
}

export async function downloadRecordsExport(query: Omit<RecordQuery, 'page' | 'pageSize'>, format: 'csv' | 'json' = 'csv') {
  const res = await request.get('/api/collect/records/export', {
    params: { ...query, format },
    responseType: 'blob',
  })
  const disposition = res.headers['content-disposition'] || ''
  const fallback = format === 'csv' ? '搜集记录.csv' : '搜集记录.json'
  const filename = filenameFromDisposition(disposition, fallback)
  const url = URL.createObjectURL(res.data)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(url)
}

// ---- 催交核对：贴入应交名单，与已提交记录比对 ----

export interface RosterMatched {
  item: string
  response_id: number
}

export interface RosterResult {
  total: number
  submitted: number
  matched: RosterMatched[]
  missing: string[]
}

export function rosterCheck(id: number | string, items: string[]) {
  return request.post(`/api/collect/collections/${id}/roster-check`, { items })
}

// ---- 回收统计：按日趋势 + 选项分布 ----

export interface StatsDaily {
  date: string
  count: number
}

export interface StatsChoice {
  key: string
  label: string
  type: 'select' | 'multiselect'
  counts: { option: string; count: number }[]
  empty: number
}

export interface CollectStats {
  total: number
  today: number
  daily: StatsDaily[]
  choices: StatsChoice[]
  attachments: { files: number; size: number }
}

export function getStats(id: number | string) {
  return request.get(`/api/collect/collections/${id}/stats`)
}

export function deleteResponse(responseId: number) {
  return request.delete(`/api/collect/responses/${responseId}`)
}

export function batchDeleteResponses(ids: number[]) {
  return request.post('/api/collect/responses/batch-delete', { ids })
}

// 这些 URL 是直接给 <a href> / <img src> 用的，浏览器会自行发起请求，
// 不经过 axios 的 baseURL，所以必须自己拼 BASE_URL 前缀。
// 飞牛网关下应用挂在 /app/techfunway-collect/，漏了前缀就 404（二维码不显示、
// 附件下载和打包 404）。
const apiBase = () => import.meta.env.BASE_URL || '/'

export function exportUrl(id: number, format: 'csv' | 'json', status: RecordStatus | '' = '', q = '') {
  const params = new URLSearchParams({ format })
  if (status) params.set('status', status)
  if (q.trim()) params.set('q', q.trim())
  return `${apiBase()}api/collect/collections/${id}/export?${params.toString()}`
}

export function zipUrl(id: number) {
  return `${apiBase()}api/collect/collections/${id}/attachments.zip`
}

export function attachmentDownloadUrl(attachmentId: number) {
  return `${apiBase()}api/collect/attachments/${attachmentId}/download`
}

// 二维码走框架公开接口 /api/qrcode（带 IP 限流）：<img> 标签带不了
// Authorization，业务侧认证接口对 img 不可用。
// 只适合少量图片（填写页分享弹窗）。后台批量场景用下面的 fetchQRCodeBlob。
export function qrcodeUrl(content: string) {
  return `${apiBase()}api/qrcode?content=${encodeURIComponent(content)}`
}

/**
 * fetchQRCodeBlob 用 axios 取二维码图片（认证接口，不受公开组 IP 限流影响）。
 *
 * 为什么需要它：标签页一次要出几百张二维码，走公开接口会撞上
 * 「每分钟 20 次」的 IP 限流（HTTP 429），整页二维码变空白。
 * `<img src>` 又带不了 Authorization，所以改成用 axios 取回 blob、
 * 再转成 objectURL 给 img 用——既带上了 token，也不占用公开限流额度。
 */
export function fetchQRCodeBlob(text: string, size = 480) {
  return request.get<Blob>('/api/collect/qrcode-auth', {
    params: { text, size },
    responseType: 'blob',
  })
}

// ---- 公开（免登录）接口 ----

export function getPublicForm(token: string) {
  return request.get(`/api/collect/public/${token}`)
}

export function submitPublicForm(token: string, values: Record<string, unknown>) {
  return request.post(`/api/collect/public/${token}`, { values })
}

export function uploadPublicAttachment(token: string, file: File, editCode = '') {
  const form = new FormData()
  form.append('file', file)
  return request.post(
    `/api/collect/public/${token}/upload${editCode ? `?code=${encodeURIComponent(editCode)}` : ''}`,
    form,
    { headers: { 'Content-Type': 'multipart/form-data' } },
  )
}

export function getMyResponse(token: string, code: string) {
  return request.get(`/api/collect/public/${token}/mine`, { params: { code } })
}

export function updateMyResponse(token: string, code: string, values: Record<string, unknown>) {
  return request.put(`/api/collect/public/${token}/mine?code=${encodeURIComponent(code)}`, { values })
}

// ---- 常量 ----

export const FIELD_TYPE_LABELS: Record<FieldType, string> = {
  text: '单行文本',
  textarea: '多行文本',
  number: '数字',
  date: '日期',
  select: '单选',
  multiselect: '多选',
  file: '附件',
  phone: '手机号',
  idcard: '身份证号',
}

export const FIELD_TYPE_ICONS: Record<FieldType, string> = {
  text: 'M11 5H6a2 2 0 00-2 2v11a2 2 0 002 2h11a2 2 0 002-2v-5m-1.414-9.414a2 2 0 112.828 2.828L11.828 15H9v-2.828l8.586-8.586z',
  textarea: 'M4 6h16M4 12h16M4 18h7',
  number: 'M7 20l10-16M7 16l-4 4m0-4v4h4m6-12l4-4m0 4V4h-4',
  date: 'M8 7V3m8 4V3m-9 8h10M5 21h14a2 2 0 002-2V7a2 2 0 00-2-2H5a2 2 0 00-2 2v12a2 2 0 002 2z',
  select: 'M19 9l-7 7-7-7',
  multiselect: 'M9 5H7a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2V7a2 2 0 00-2-2h-2M9 5a2 2 0 002 2h2a2 2 0 002-2M9 5a2 2 0 012-2h2a2 2 0 012 2m-6 9l2 2 4-4',
  file: 'M15.172 7l-6.586 6.586a2 2 0 102.828 2.828l6.414-6.586a4 4 0 10-5.656-5.656l-6.415 6.585a6 6 0 108.486 8.486L20.5 13',
  phone: 'M3 5a2 2 0 012-2h3.28a1 1 0 01.948.684l1.498 4.493a1 1 0 01-.502 1.21l-2.257 1.13a11.042 11.042 0 005.516 5.516l1.13-2.257a1 1 0 011.21-.502l4.493 1.498a1 1 0 01.684.949V19a2 2 0 01-2 2h-1C9.716 21 3 14.284 3 6V5z',
  idcard: 'M4 5h16a1 1 0 011 1v12a1 1 0 01-1 1H4a1 1 0 01-1-1V6a1 1 0 011-1zm3.5 8a2 2 0 104 0 2 2 0 10-4 0M7.5 16c.5-1.5 3.5-1.5 4 0M15 10h4M15 14h4',
}

export const DEDUP_STRATEGY_LABELS: Record<DedupStrategy, string> = {
  allow: '允许重复',
  reject: '拒绝重复',
  overwrite: '覆盖写入',
}
