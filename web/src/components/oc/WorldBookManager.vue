<template>
  <div class="wbm-wrap" v-loading="loading">
    <div class="wbm-bar">
      <el-select v-model="bookId" placeholder="选择世界书" style="width: 220px" @change="loadEntries">
        <el-option v-for="b in books" :key="b.id" :label="`${b.title}（v${b.version}）`" :value="b.id" />
      </el-select>
      <el-button size="small" type="primary" @click="createBook">新建世界书</el-button>
      <el-button size="small" :disabled="!book" @click="openBookEdit()">编辑世界书</el-button>
      <el-popconfirm v-if="book" title="删除该世界书？条目将一并隐藏，操作可追溯。" @confirm="removeBook">
        <template #reference>
          <el-button size="small" type="danger" plain :disabled="!book">删除世界书</el-button>
        </template>
      </el-popconfirm>
      <el-button size="small" :disabled="!bookId" @click="openEntry()">新建条目</el-button>
      <span class="wbm-tip">设定按键触发注入（酒馆 Lorebook 玩法）：对话里出现触发词才进提示词</span>
    </div>

    <el-descriptions v-if="book" :column="4" size="small" border class="wbm-desc">
      <el-descriptions-item label="扫描深度">{{ book.scan_depth }} 条</el-descriptions-item>
      <el-descriptions-item label="Token 预算">{{ book.token_budget }}</el-descriptions-item>
      <el-descriptions-item label="递归触发">{{ book.recursive_scan ? '开' : '关' }}</el-descriptions-item>
      <el-descriptions-item label="可见性">{{ book.visibility === 'public' ? '公开' : '私有' }}</el-descriptions-item>
    </el-descriptions>

    <el-table :data="entries" size="small">
      <el-table-column label="触发词" min-width="140">
        <template #default="{ row }">
          <el-tag v-for="k in row.key.split(',')" :key="k" size="small" style="margin-right:4px">{{ k.trim() }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column label="内容" min-width="260">
        <template #default="{ row }">
          <div class="wbm-content">{{ row.content }}</div>
        </template>
      </el-table-column>
      <el-table-column label="触发" width="120">
        <template #default="{ row }">
          <el-tag v-if="row.constant" size="small" type="warning">常驻</el-tag>
          <el-tag v-else size="small" type="info">{{ row.probability }}%</el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="insertion_order" label="顺序" width="70" />
      <el-table-column label="操作" width="130">
        <template #default="{ row }">
          <el-button size="small" text type="primary" @click="openEntry(row)">编辑</el-button>
          <el-popconfirm title="删除该条目？" @confirm="removeEntry(row)">
            <template #reference><el-button size="small" text type="danger">删除</el-button></template>
          </el-popconfirm>
        </template>
      </el-table-column>
      <template #empty><el-empty description="还没有条目" :image-size="60" /></template>
    </el-table>

    <el-dialog v-model="dlg" :title="form.id ? '编辑条目' : '新建条目'" width="640px">
      <el-form label-width="96px" size="default">
        <el-form-item label="条目名"><el-input v-model="form.key" placeholder="同时作为主触发词，多个用逗号分隔" /></el-form-item>
        <el-form-item label="分类">
          <el-select v-model="form.kind">
            <el-option label="世界观" value="world" /><el-option label="势力" value="faction" />
            <el-option label="地点" value="place" /><el-option label="规则" value="rule" /><el-option label="事件" value="event" />
          </el-select>
        </el-form-item>
        <el-form-item label="次触发词"><el-input v-model="form.secondary_keys" placeholder="可选：配合 selective 逻辑" /></el-form-item>
        <el-form-item label="内容"><el-input v-model="form.content" type="textarea" :rows="5" /></el-form-item>
        <el-row :gutter="12">
          <el-col :span="8"><el-form-item label="常驻"><el-switch v-model="form.constant" /></el-form-item></el-col>
          <el-col :span="8"><el-form-item label="概率"><el-input-number v-model="form.probability" :min="1" :max="100" /></el-form-item></el-col>
          <el-col :span="8"><el-form-item label="插入顺序"><el-input-number v-model="form.insertion_order" :min="1" :max="999" /></el-form-item></el-col>
        </el-row>
        <el-row :gutter="12">
          <el-col :span="8">
            <el-form-item label="位置">
              <el-select v-model="form.position">
                <el-option label="角色定义前" :value="0" /><el-option label="角色定义后" :value="1" />
                <el-option label="对话内" :value="4" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="8"><el-form-item label="包含组"><el-input v-model="form.group" placeholder="同组只取其一" /></el-form-item></el-col>
          <el-col :span="8"><el-form-item label="启用"><el-switch v-model="form.enabled" /></el-form-item></el-col>
        </el-row>
      </el-form>
      <template #footer>
        <el-button @click="dlg = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="saveEntry">保存</el-button>
      </template>
    </el-dialog>

    <!-- 编辑已有世界书：标题 / 简介 / 可见性 -->
    <el-dialog v-model="editBookDlg" title="编辑世界书" width="480px">
      <el-form label-width="86px" size="default">
        <el-form-item label="世界标题">
          <el-input v-model="editBookForm.title" maxlength="128" />
        </el-form-item>
        <el-form-item label="简介">
          <el-input v-model="editBookForm.summary" type="textarea" :rows="3" maxlength="500" placeholder="可选：一句话设定说明" />
        </el-form-item>
        <el-form-item label="可见性">
          <el-radio-group v-model="editBookForm.visibility">
            <el-radio-button value="private">私有</el-radio-button>
            <el-radio-button value="public">公开（需审核）</el-radio-button>
          </el-radio-group>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="editBookDlg = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="saveBookEdit">保存</el-button>
      </template>
    </el-dialog>

    <!-- 新建世界：先世界后角色；散户也走世界创建 -->
    <el-dialog v-model="createDlg" title="新建世界（创建角色前必须先有世界）" width="460px">
      <el-form label-width="86px">
        <el-form-item label="世界标题">
          <el-input v-model="newWorld.title" maxlength="128" placeholder="如：雾港纪事 / 我的散人设定" />
        </el-form-item>
        <el-form-item label="世界类型">
          <el-radio-group v-model="newWorld.kind">
            <el-radio-button value="normal">普通世界</el-radio-button>
            <el-radio-button value="solo">散户世界</el-radio-button>
          </el-radio-group>
          <div class="wbm-hint">散户不推荐，但若需要，也会先建一本独立的散户世界，角色再绑定到它。</div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createDlg = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="saveNewWorld">创建世界</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue';
import { ElMessage } from 'element-plus';
import { ocApi, type OcWorldBook, type OcWorldEntry } from '@/api/oc';

const props = defineProps<{ groupId: number }>();

const loading = ref(false);
const saving = ref(false);
const books = ref<OcWorldBook[]>([]);
const bookId = ref<number>(0);
const book = ref<OcWorldBook | null>(null);
const entries = ref<OcWorldEntry[]>([]);

const dlg = ref(false);
const form = reactive<Partial<OcWorldEntry>>({
  key: '', kind: 'world', content: '', secondary_keys: '', constant: false,
  probability: 100, insertion_order: 100, position: 1, group: '', enabled: true,
});

async function loadBooks() {
  loading.value = true;
  try {
    const res = await ocApi.listBooks({ scope: 'mine' });
    books.value = res.data.data?.list || [];
    if (!bookId.value && books.value.length > 0) {
      bookId.value = books.value[0].id;
      await loadEntries();
    }
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '加载世界书失败');
  } finally {
    loading.value = false;
  }
}

async function loadEntries() {
  if (!bookId.value) return;
  loading.value = true;
  try {
    const res = await ocApi.getBook(bookId.value);
    book.value = res.data.data || null;
    entries.value = book.value?.entries || [];
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '加载条目失败');
  } finally {
    loading.value = false;
  }
}

const createDlg = ref(false);
const newWorld = reactive({ title: '', kind: 'normal' });

function createBook() {
  newWorld.title = '';
  newWorld.kind = 'normal';
  createDlg.value = true;
}

async function saveNewWorld() {
  const title = newWorld.title.trim();
  if (!title) { ElMessage.warning('请填写世界标题'); return; }
  saving.value = true;
  try {
    const b = await ocApi.createBook({
      title, kind: newWorld.kind, group_id: props.groupId || 0,
    });
    createDlg.value = false;
    ElMessage.success(newWorld.kind === 'solo' ? '已创建散户世界' : '已创建世界');
    await loadBooks();
    const id = (b as any)?.data?.data?.id;
    if (id) {
      bookId.value = id;
      await loadEntries();
    }
  } catch (e: any) { ElMessage.error(e?.response?.data?.message || '创建失败'); }
  finally { saving.value = false; }
}

function openEntry(e?: OcWorldEntry) {
  Object.assign(form, e ? { ...e } : {
    id: undefined, key: '', kind: 'world', content: '', secondary_keys: '', constant: false,
    probability: 100, insertion_order: 100, position: 1, group: '', enabled: true,
  });
  dlg.value = true;
}

async function saveEntry() {
  if (!bookId.value) return;
  if (!form.key?.trim() || !form.content?.trim()) {
    ElMessage.warning('触发词与内容不能为空');
    return;
  }
  saving.value = true;
  try {
    // 后端 binding 结构体无 json tag，只做大小写不敏感字段名匹配：
    // 必须传 camelCase，snake_case（secondary_keys / insertion_order）会被静默丢掉。
    await ocApi.saveEntry(bookId.value, {
      id: form.id,
      kind: form.kind,
      key: form.key,
      content: form.content,
      secondaryKeys: form.secondary_keys,
      selective: form.selective,
      logic: form.logic,
      constant: form.constant,
      enabled: form.enabled,
      probability: form.probability,
      caseSensitive: form.case_sensitive,
      wholeWord: form.whole_word,
      insertionOrder: form.insertion_order,
      priority: form.priority,
      position: form.position,
      depth: form.depth,
      group: form.group,
      sortOrder: form.sort_order,
    });
    ElMessage.success('已保存');
    dlg.value = false;
    await loadEntries();
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '保存失败');
  } finally {
    saving.value = false;
  }
}

async function removeEntry(e: OcWorldEntry) {
  try {
    await ocApi.deleteEntry(bookId.value, e.id);
    ElMessage.success('已删除');
    await loadEntries();
  } catch (err: any) {
    ElMessage.error(err?.response?.data?.message || '删除失败');
  }
}

const editBookDlg = ref(false);
const editBookForm = reactive({ title: '', summary: '', visibility: 'private' });

function openBookEdit() {
  if (!book.value) return;
  editBookForm.title = book.value.title || '';
  editBookForm.summary = book.value.summary || '';
  editBookForm.visibility = book.value.visibility === 'public' ? 'public' : 'private';
  editBookDlg.value = true;
}

async function saveBookEdit() {
  if (!bookId.value) return;
  if (!editBookForm.title.trim()) { ElMessage.warning('请填写世界标题'); return; }
  saving.value = true;
  try {
    await ocApi.updateBook(bookId.value, {
      title: editBookForm.title.trim(),
      summary: editBookForm.summary,
      visibility: editBookForm.visibility,
    });
    editBookDlg.value = false;
    ElMessage.success('世界书已保存');
    await loadBooks();
    book.value = books.value.find((b) => b.id === bookId.value) || book.value;
    await loadEntries();
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '保存失败');
  } finally {
    saving.value = false;
  }
}

async function removeBook() {
  if (!bookId.value) return;
  try {
    await ocApi.deleteBook(bookId.value);
    ElMessage.success('已删除世界书');
    const removed = bookId.value;
    bookId.value = 0;
    book.value = null;
    entries.value = [];
    books.value = books.value.filter((b) => b.id !== removed);
    await loadBooks();
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '删除失败');
  }
}

onMounted(loadBooks);
</script>

<style scoped>
.wbm-hint { font-size: .75rem; color: var(--text-muted, #888); margin-top: 6px; line-height: 1.5; }
.wbm-bar { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; margin-bottom: 10px; }
.wbm-tip { font-size: 0.75rem; color: var(--text-muted); }
.wbm-desc { margin-bottom: 10px; }
.wbm-content {
  font-size: 0.8rem; line-height: 1.6; max-height: 60px; overflow: hidden;
  display: -webkit-box; -webkit-line-clamp: 3; -webkit-box-orient: vertical;
}
</style>
