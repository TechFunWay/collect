import test from 'node:test'
import assert from 'node:assert/strict'
import { printCellValue } from '../src/utils/print.ts'

test('same field key only renders in its own collection column', () => {
  const column = { collectionId: 1, fieldKey: 'f_shared' }
  const sameCollection = {
    collection_id: 1,
    values: { f_shared: 'right-value' },
    fields: [{ key: 'f_shared', type: 'text' }],
  }
  const otherCollection = {
    collection_id: 2,
    values: { f_shared: 'wrong-value' },
    fields: [{ key: 'f_shared', type: 'number' }],
  }
  assert.equal(printCellValue(sameCollection, column), 'right-value')
  assert.equal(printCellValue(otherCollection, column), '')
})

test('file and multiselect values keep their existing display formats', () => {
  const fileItem = {
    collection_id: 1,
    values: { f_files: [{ name: 'a.png' }, { name: 'b.pdf' }] },
    fields: [{ key: 'f_files', type: 'file' }],
  }
  assert.equal(printCellValue(fileItem, { collectionId: 1, fieldKey: 'f_files' }), 'a.png；b.pdf')

  const multiItem = {
    collection_id: 1,
    values: { f_tags: ['甲', '乙'] },
    fields: [{ key: 'f_tags', type: 'multiselect' }],
  }
  assert.equal(printCellValue(multiItem, { collectionId: 1, fieldKey: 'f_tags' }), '甲、乙')
})
