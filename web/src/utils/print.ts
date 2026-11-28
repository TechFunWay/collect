export interface PrintField {
  key: string
  type?: string
}

export interface PrintItem {
  collection_id: number
  values?: Record<string, unknown>
  fields?: PrintField[]
}

export interface PrintColumn {
  collectionId: number
  fieldKey: string
}

export function printCellValue(item: PrintItem, col: PrintColumn): string {
  if (item.collection_id !== col.collectionId) return ''
  const field = (item.fields || []).find((candidate) => candidate.key === col.fieldKey)
  const value = item.values?.[col.fieldKey]
  if (value === undefined || value === null) return ''
  if (Array.isArray(value)) {
    if (field?.type === 'file') {
      return value.map((entry) => (entry as { name?: string }).name || '').filter(Boolean).join('；')
    }
    return value.map((entry) => String(entry)).join('、')
  }
  return String(value)
}
