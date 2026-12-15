<template>
  <div class="page-container animate-fade-in">
    <PageHeader title="数据集" description="把成百上千个选项放这里统一维护，表单字段关联数据集即可，不必手填">
      <template #actions>
        <button class="btn-brand" @click="openCreate">新建数据集</button>
      </template>
    </PageHeader>

    <div class="surface rounded-2xl p-4 mb-4">
      <div class="flex flex-wrap items-center gap-2">
        <input v-model="keyword" class="input-field w-56 !py-1.5" placeholder="搜索数据集名称" @keyup.enter="reload(1)" />
        <button class="btn-ghost !py-1.5" @click="reload(1)">搜索</button>
        <div class="flex-1"></div>
        <span class="text-xs text-muted-foreground">共 {{ total }} 个</span>
      </div>
    </div>

    <div v-if="loading" class="text-sm text-muted-foreground py-16 text-center">加载中…</div>

    <div v-else-if="items.length === 0" class="surface rounded-2xl p-10 text-center">
      <p class="text-sm text-muted-foreground mb-3">还没有数据集</p>
      <p class="text-xs text-muted-foreground mb-4">
        如果你有几百上千个产品、车间、型号之类的选项，先在这里建一个数据集批量导入，
        再让表单字段关联它。
      </p>
      <button class="btn-brand" @click="openCreate">新建数据集</button>
    </div>

    <div v-else class="surface rounded-2xl overflow-hidden">
      <table class="w-full text-sm">
        <thead class="bg-muted/50 text-xs text-muted-foreground">
          <tr>
            <th class="px-4 py-2.5 text-left font-medium">名称</th>
            <th class="px-4 py-2.5 text-left font-medium w-24">条目数</th>
            <th class="px-4 py-2.5 text-left font-medium w-24">被引用</th>
            <th class="px-4 py-2.5 text-left font-medium w-40">更新时间</th>
            <th class="px-4 py-2.5 text-right font-medium w-40">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="d in items" :key="d.id" class="border-t border-border hover:bg-muted/30">
            <td class="px-4 py-2.5">
              <p class="font-medium text-foreground">{{ d.name }}</p>
              <p v-if="d.note" class="text-xs text-muted-foreground truncate max-w-md">{{ d.note }}</p>
            </td>
            <td class="px-4 py-2.5 text-muted-foreground">{{ d.item_count }}</td>
            <td class="px-4 py-2.5">
              <span v-if="d.usage_count > 0" class="text-brand-600 dark:text-brand-400">{{ d.usage_count }} 个表单</span>
              <span v-else class="text-muted-foreground">—</span>
            </td>
            <td class="px-4 py-2.5 text-muted-foreground text-xs">{{ formatDateTime(d.updated_at) }}</td>
            <td class="px-4 py-2.5 text-right whitespace-nowrap">
              <button class="text-brand-600 dark:text-brand-400 hover:underline text-xs" @click="openEdit(d)">编辑条目</button>
              <button class="ml-3 text-red-500 hover:underline text-xs" @click="askDelete(d)">删除</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <div v-if="total > pageSize" class="flex items-center justify-between mt-3 text-sm">
      <span class="text-muted-foreground">第 {{ page }} / {{ totalPages }} 页</span>
      <div class="flex gap-2">
        <button class="btn-ghost !py-1" :disabled="page <= 1" @click="reload(page - 1)">上一页</button>
        <button class="btn-ghost !py-1" :disabled="page >= totalPages" @click="reload(page + 1)">下一页</button>
      </div>
    </div>

    <!-- 新建 / 编辑弹窗 -->
    <Modal v-model="editorVisible" :title="editing ? '编辑数据集' : '新建数据集'">
      <div class="space-y-3">
        <div>
          <label class="block text-sm font-medium text-foreground mb-1">名称</label>
          <input v-model="form.name" class="input-field w-full" placeholder="例如：产品清单" maxlength="120" />
        </div>
        <div>
          <label class="block text-sm font-medium text-foreground mb-1">说明（可选）</label>
          <input v-model="form.note" class="input-field w-full" placeholder="这个数据集是干什么用的" maxlength="500" />
        </div>
        <!-- 条目：新建时批量粘贴；已有数据集可逐条编辑 -->
        <div v-if="!editing">
          <label class="block text-sm font-medium text-foreground mb-1">
            条目
            <span class="text-xs font-normal text-muted-foreground">（一行一个，可从表格直接粘贴；空行与 # 开头的行自动跳过）</span>
          </label>
          <textarea
            v-model="form.text"
            class="input-field w-full min-h-48 font-mono text-xs"
            placeholder="产品A&#10;产品B&#10;产品C"
          ></textarea>
          <p class="text-xs text-muted-foreground mt-1">
            当前 {{ parsedCount }} 条
            <span class="mx-1">·</span>
            也可以直接传 Excel/CSV：先建好数据集再点「从 Excel 导入」
          </p>
        </div>

        <!-- 已有数据集：逐条编辑，每条有稳定 ID，改一条不影响其他 -->
        <div v-else class="space-y-2">
          <div class="flex flex-wrap items-center gap-2">
            <label class="text-sm font-medium text-foreground">条目</label>
            <input v-model="itemQuery" class="input-field !w-40 !py-1 text-xs" placeholder="搜索条目" @keyup.enter="reloadItems(1)" />
            <button class="btn-ghost !py-1 text-xs" @click="reloadItems(1)">搜索</button>
            <div class="flex-1"></div>
            <span class="text-xs text-muted-foreground">共 {{ itemTotal }} 条</span>
            <button class="btn-ghost !py-1 text-xs" @click="openFileImport">从 Excel 导入</button>
          </div>

          <!-- 新增一条 -->
          <div class="flex items-center gap-2">
            <input v-model="newItemValue" class="input-field flex-1 !py-1.5 text-sm" placeholder="输入新条目后回车添加" @keyup.enter="addItem" />
            <button class="btn-brand !px-3 !py-1.5 text-xs" :disabled="addingItem || !newItemValue.trim()" @click="addItem">
              {{ addingItem ? '添加中…' : '添加' }}
            </button>
          </div>

          <div class="max-h-64 overflow-auto rounded-lg border border-border">
            <div v-if="itemLoading" class="p-4 text-center text-xs text-muted-foreground">加载中…</div>
            <div v-else-if="itemRows.length === 0" class="p-4 text-center text-xs text-muted-foreground">没有条目</div>
            <div
              v-for="(it, idx) in itemRows"
              :key="it.id"
              class="flex items-center gap-2 px-2 py-1.5 border-b border-border last:border-b-0 hover:bg-muted/30"
            >
              <span class="w-8 shrink-0 text-right text-xs text-muted-foreground">{{ (itemPage - 1) * itemPageSize + idx + 1 }}</span>
              <input
                v-if="editingItemId === it.id"
                v-model="editingItemValue"
                class="input-field flex-1 !py-1 text-sm"
                @keyup.enter="saveItem(it)"
                @keyup.esc="editingItemId = 0"
              />
              <span v-else class="flex-1 truncate text-sm text-foreground">{{ it.value }}</span>
              <template v-if="editingItemId === it.id">
                <button class="text-verify hover:underline text-xs" @click="saveItem(it)">保存</button>
                <button class="text-muted-foreground hover:underline text-xs" @click="editingItemId = 0">取消</button>
              </template>
              <template v-else>
                <button class="text-brand-600 dark:text-brand-400 hover:underline text-xs" @click="startEditItem(it)">改</button>
                <button class="text-red-500 hover:underline text-xs" @click="removeItem(it)">删</button>
              </template>
            </div>
          </div>

          <div v-if="itemTotal > itemPageSize" class="flex items-center justify-between text-xs">
            <span class="text-muted-foreground">第 {{ itemPage }} / {{ itemTotalPages }} 页</span>
            <div class="flex gap-2">
              <button class="btn-ghost !py-1 text-xs" :disabled="itemPage <= 1" @click="reloadItems(itemPage - 1)">上一页</button>
              <button class="btn-ghost !py-1 text-xs" :disabled="itemPage >= itemTotalPages" @click="reloadItems(itemPage + 1)">下一页</button>
            </div>
          </div>

          <p class="text-xs text-amber-600 dark:text-amber-400">
            改动只影响之后新建的表单，已建表单存的是保存时的快照
          </p>
        </div>
        <p v-if="error" class="text-sm text-red-500">{{ error }}</p>
        <div class="flex justify-end gap-2 pt-1">
          <button class="btn-ghost" @click="editorVisible = false">取消</button>
          <button class="btn-brand" :disabled="saving" @click="save">{{ saving ? '保存中…' : '保存' }}</button>
        </div>
      </div>
    </Modal>

    <!-- 从 Excel/CSV 导入：先预览选列，再确认写入 -->
    <Modal v-model="importVisible" title="从 Excel 导入条目">
      <div class="space-y-3">
        <div v-if="!previewData" class="space-y-2">
          <p class="text-xs text-muted-foreground">
            支持 .xlsx 与 .csv。上传后会先解析预览，让你确认用哪一列，不会直接写入。
          </p>
          <input
            ref="fileInput"
            type="file"
            accept=".xlsx,.csv,.txt"
            class="block w-full text-sm text-foreground file:mr-3 file:py-1.5 file:px-3 file:rounded-lg file:border-0 file:bg-brand-600 file:text-white file:text-xs hover:file:bg-brand-700 file:cursor-pointer"
            @change="onFilePicked"
          />
          <p v-if="parsing" class="text-xs text-muted-foreground">解析中…</p>
          <p v-if="importError" class="text-sm text-red-500">{{ importError }}</p>
        </div>

        <div v-else class="space-y-3">
          <p class="text-sm text-foreground">
            {{ previewData.file_name }}：共 {{ previewData.total_rows }} 行、{{ previewData.columns }} 列
          </p>

          <!-- 预览表格：让用户确认列位置 -->
          <div class="max-h-40 overflow-auto rounded-lg border border-border">
            <table class="w-full text-xs">
              <tbody>
                <tr
                  v-for="(row, ri) in previewData.preview"
                  :key="ri"
                  :class="ri === 0 && skipHeader ? 'bg-muted/60 font-medium' : ''"
                >
                  <td class="px-2 py-1 text-muted-foreground w-8 text-right border-r border-border">{{ ri + 1 }}</td>
                  <td
                    v-for="(cell, ci) in row"
                    :key="ci"
                    class="px-2 py-1 truncate max-w-40 border-r border-border last:border-r-0"
                    :class="ci === column ? 'bg-brand-50 dark:bg-brand-500/15 text-brand-700 dark:text-brand-300' : ''"
                  >{{ cell || '（空）' }}</td>
                </tr>
              </tbody>
            </table>
          </div>

          <!-- 选列 -->
          <div>
            <label class="block text-sm font-medium text-foreground mb-1">用哪一列作为条目</label>
            <select v-model.number="column" class="input-field w-full cursor-pointer">
              <option v-for="ci in previewData.columns" :key="ci - 1" :value="ci - 1">
                第 {{ ci }} 列{{ headerLabel(ci - 1) }}
              </option>
            </select>
          </div>

          <label class="inline-flex items-center gap-1.5 text-sm text-foreground cursor-pointer">
            <input v-model="skipHeader" type="checkbox" class="accent-brand-600" />
            首行是表头，跳过
          </label>

          <div>
            <label class="block text-sm font-medium text-foreground mb-1">导入方式</label>
            <div class="flex gap-3 text-sm">
              <label class="inline-flex items-center gap-1.5 cursor-pointer text-foreground">
                <input v-model="importMode" type="radio" value="append" class="accent-brand-600" />
                追加（跳过重复）
              </label>
              <label class="inline-flex items-center gap-1.5 cursor-pointer text-foreground">
                <input v-model="importMode" type="radio" value="replace" class="accent-brand-600" />
                清空后导入
              </label>
            </div>
            <p v-if="importMode === 'replace'" class="text-xs text-red-500 mt-1">
              会先删除该数据集现有的全部条目，请确认
            </p>
          </div>

          <p v-if="importResult" class="text-sm text-verify">
            导入完成：新增 {{ importResult.added }} 条，现有共 {{ importResult.total }} 条
          </p>
          <p v-if="importError" class="text-sm text-red-500">{{ importError }}</p>
        </div>

        <div class="flex justify-end gap-2 pt-1">
          <button class="btn-ghost" @click="closeImport">{{ previewData && !importResult ? '返回' : '关闭' }}</button>
          <button
            v-if="previewData && !importResult"
            class="btn-brand"
            :disabled="importing"
            @click="doFileImport"
          >{{ importing ? '导入中…' : '开始导入' }}</button>
        </div>
      </div>
    </Modal>

    <ConfirmDialog
      v-model="confirmVisible"
      title="删除数据集"
      :message="`确定删除「${pendingDelete?.name || ''}」吗？` + (pendingDelete?.usage_count ? `有 ${pendingDelete.usage_count} 个表单引用了它，这些表单的选项已保存快照、不受影响，但之后无法再关联。` : '')"
      confirm-text="删除"
      @confirm="doDelete"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import PageHeader from '../components/PageHeader.vue'
import Modal from '../components/Modal.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import {
  createDataset, deleteDataset, listDatasets, updateDataset,
  listDatasetItems, createDatasetItem, updateDatasetItem, deleteDatasetItem,
  previewDatasetImport, importDatasetFile,
  type Dataset, type DatasetItemRow,
} from '../api/collect'
import { formatDateTime } from '../utils/datetime'

const loading = ref(true)
const items = ref<Dataset[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const keyword = ref('')
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / pageSize.value)))

async function reload(toPage?: number) {
  if (toPage) page.value = toPage
  loading.value = true
  try {
    const res = await listDatasets({ page: page.value, page_size: pageSize.value, q: keyword.value.trim() })
    if (res.data?.code === 0) {
      items.value = res.data.data.items || []
      total.value = res.data.data.total || 0
    }
  } finally {
    loading.value = false
  }
}

onMounted(() => reload())

// ---- 新建 / 编辑 ----

const editorVisible = ref(false)
const editing = ref<Dataset | null>(null)
const saving = ref(false)
const error = ref('')
const form = reactive({ name: '', note: '', text: '' })

// 实时统计粘贴了多少条（与后端同样的清洗规则）
const parsedCount = computed(() => {
  const lines = form.text.split(/\r?\n/)
  const seen = new Set<string>()
  for (const line of lines) {
    const cells = line.includes('\t') ? line.split('\t') : [line]
    for (const c of cells) {
      const v = c.trim()
      if (v && !v.startsWith('#')) seen.add(v)
    }
  }
  return seen.size
})

function openCreate() {
  editing.value = null
  form.name = ''
  form.note = ''
  form.text = ''
  error.value = ''
  editorVisible.value = true
}

async function openEdit(d: Dataset) {
  editing.value = d
  form.name = d.name
  form.note = d.note || ''
  form.text = ''
  error.value = ''
  editorVisible.value = true
  // 取回完整条目填进文本框
  // 已有数据集走「逐条编辑」模式，不需要把全量条目读进文本框
  itemQuery.value = ''
  itemPage.value = 1
  newItemValue.value = ''
  editingItemId.value = 0
  await reloadItems(1)
}

async function save() {
  if (!form.name.trim()) {
    error.value = '请填写名称'
    return
  }
  saving.value = true
  error.value = ''
  try {
    const payload = { name: form.name.trim(), note: form.note.trim(), text: form.text }
    const res = editing.value
      ? await updateDataset(editing.value.id, payload)
      : await createDataset(payload)
    if (res.data?.code === 0) {
      editorVisible.value = false
      await reload(editing.value ? page.value : 1)
    } else {
      error.value = res.data?.message || '保存失败'
    }
  } catch (e: unknown) {
    error.value = (e as { response?: { data?: { message?: string } } })?.response?.data?.message || '保存失败'
  } finally {
    saving.value = false
  }
}

// ---- 条目（已有数据集逐条编辑）----

const itemRows = ref<DatasetItemRow[]>([])
const itemTotal = ref(0)
const itemPage = ref(1)
const itemPageSize = ref(100)
const itemQuery = ref('')
const itemLoading = ref(false)
const itemTotalPages = computed(() => Math.max(1, Math.ceil(itemTotal.value / itemPageSize.value)))

const newItemValue = ref('')
const addingItem = ref(false)
const editingItemId = ref(0)
const editingItemValue = ref('')

async function reloadItems(toPage?: number) {
  if (!editing.value) return
  if (toPage) itemPage.value = toPage
  itemLoading.value = true
  try {
    const res = await listDatasetItems(editing.value.id, {
      page: itemPage.value,
      page_size: itemPageSize.value,
      q: itemQuery.value.trim(),
    })
    if (res.data?.code === 0) {
      itemRows.value = res.data.data.items || []
      itemTotal.value = res.data.data.total || 0
    }
  } finally {
    itemLoading.value = false
  }
}

async function addItem() {
  if (!editing.value || !newItemValue.value.trim()) return
  addingItem.value = true
  try {
    const res = await createDatasetItem(editing.value.id, newItemValue.value.trim())
    if (res.data?.code === 0) {
      newItemValue.value = ''
      await reloadItems()
      // 列表里的条目数也要跟着更新
      await reload(page.value)
    } else {
      error.value = res.data?.message || '添加失败'
    }
  } catch (e: unknown) {
    error.value = (e as { response?: { data?: { message?: string } } })?.response?.data?.message || '添加失败'
  } finally {
    addingItem.value = false
  }
}

function startEditItem(it: DatasetItemRow) {
  editingItemId.value = it.id
  editingItemValue.value = it.value
}

async function saveItem(it: DatasetItemRow) {
  if (!editing.value) return
  const v = editingItemValue.value.trim()
  if (!v) return
  try {
    const res = await updateDatasetItem(editing.value.id, it.id, v)
    if (res.data?.code === 0) {
      editingItemId.value = 0
      await reloadItems()
    } else {
      error.value = res.data?.message || '保存失败'
    }
  } catch (e: unknown) {
    error.value = (e as { response?: { data?: { message?: string } } })?.response?.data?.message || '保存失败'
  }
}

async function removeItem(it: DatasetItemRow) {
  if (!editing.value) return
  try {
    const res = await deleteDatasetItem(editing.value.id, it.id)
    if (res.data?.code === 0) {
      await reloadItems()
      await reload(page.value)
    }
  } catch {
    // 删除失败保持列表不变
  }
}

// ---- 从 Excel/CSV 导入 ----

const importVisible = ref(false)
const parsing = ref(false)
const importing = ref(false)
const importError = ref('')
const fileInput = ref<HTMLInputElement | null>(null)
const pickedFile = ref<File | null>(null)
const previewData = ref<{
  file_name: string
  total_rows: number
  columns: number
  header: string[]
  has_header: boolean
  preview: string[][]
} | null>(null)
const column = ref(0)
const skipHeader = ref(true)
const importMode = ref<'append' | 'replace'>('append')
const importResult = ref<{ added: number; total: number } | null>(null)

function openFileImport() {
  if (!editing.value) return
  parsing.value = false
  importing.value = false
  importError.value = ''
  pickedFile.value = null
  previewData.value = null
  importResult.value = null
  column.value = 0
  skipHeader.value = true
  importMode.value = 'append'
  importVisible.value = true
}

function closeImport() {
  importVisible.value = false
  // 导入成功后刷新条目列表
  if (importResult.value) {
    reloadItems(1)
    reload(page.value)
  }
}

/** 表头里该列的名字，用于下拉里显示「第 1 列（产品名称）」 */
function headerLabel(ci: number): string {
  const h = previewData.value?.header?.[ci]
  return h ? `（${h}）` : ''
}

async function onFilePicked(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file || !editing.value) return
  pickedFile.value = file
  parsing.value = true
  importError.value = ''
  try {
    const res = await previewDatasetImport(editing.value.id, file)
    if (res.data?.code === 0) {
      previewData.value = res.data.data
      // 默认跳过表头（后端已经猜过，但用户可改）
      skipHeader.value = !!res.data.data.has_header
    } else {
      importError.value = res.data?.message || '解析失败'
    }
  } catch (err: unknown) {
    importError.value =
      (err as { response?: { data?: { message?: string } } })?.response?.data?.message || '解析失败，请检查文件格式'
  } finally {
    parsing.value = false
    // 允许重复选同一个文件
    input.value = ''
  }
}

async function doFileImport() {
  if (!editing.value || !pickedFile.value) return
  importing.value = true
  importError.value = ''
  try {
    const res = await importDatasetFile(editing.value.id, pickedFile.value, {
      column: column.value,
      skipHeader: skipHeader.value,
      mode: importMode.value,
    })
    if (res.data?.code === 0) {
      importResult.value = res.data.data
      await reloadItems(1)
      await reload(page.value)
    } else {
      importError.value = res.data?.message || '导入失败'
    }
  } catch (err: unknown) {
    importError.value =
      (err as { response?: { data?: { message?: string } } })?.response?.data?.message || '导入失败，请重试'
  } finally {
    importing.value = false
  }
}

// ---- 删除 ----

const confirmVisible = ref(false)
const pendingDelete = ref<Dataset | null>(null)

function askDelete(d: Dataset) {
  pendingDelete.value = d
  confirmVisible.value = true
}

async function doDelete() {
  if (!pendingDelete.value) return
  await deleteDataset(pendingDelete.value.id)
  pendingDelete.value = null
  await reload()
}
</script>
