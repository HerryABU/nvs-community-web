<template>
    <!-- 世界书条目 -->
    <el-dialog v-model="entryDlg" :title="entryForm.id ? '编辑条目' : '新增条目'" width="640px" top="7vh">
      <el-form label-width="96px">
        <el-row :gutter="12">
          <el-col :span="10">
            <el-form-item label="分类">
              <el-select v-model="entryForm.kind" style="width: 100%">
                <el-option label="世界背景" value="world" />
                <el-option label="势力" value="faction" />
                <el-option label="地点" value="place" />
                <el-option label="规则" value="rule" />
                <el-option label="事件" value="event" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="14">
            <el-form-item label="常驻注入">
              <el-switch v-model="entryForm.constant" />
              <span class="wd-mute" style="margin-left: 8px">常驻=每次都进提示词（有固定开销）</span>
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item label="触发词" required>
          <el-input v-model="entryForm.key" placeholder="逗号分隔，如：铁堡,铁壁城" />
        </el-form-item>
        <el-form-item label="次触发词">
          <el-input v-model="entryForm.secondary_keys" placeholder="可选：需与主触发词同时命中（逗号分隔）" />
        </el-form-item>
        <el-form-item label="内容" required>
          <el-input v-model="entryForm.content" type="textarea" :rows="6" placeholder="命中触发词时才注入这段设定（省 token 的关键）" />
        </el-form-item>
        <el-row :gutter="12">
          <el-col :span="8">
            <el-form-item label="插入顺序"><el-input-number v-model="entryForm.insertion_order" :min="0" :max="9999" size="small" /></el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="优先级"><el-input-number v-model="entryForm.priority" :min="0" :max="100" size="small" /></el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="概率"><el-input-number v-model="entryForm.probability" :min="0" :max="100" size="small" /></el-form-item>
          </el-col>
        </el-row>
      </el-form>
      <template #footer>
        <el-button @click="entryDlg = false">取消</el-button>
        <el-button type="primary" :loading="entrySaving" @click="saveEntry">保存</el-button>
      </template>
    </el-dialog>
</template>

<script setup lang="ts">
import { ref, reactive } from 'vue';
import { ElMessage } from 'element-plus';
import { ocApi, type OcWorldEntry } from '@/api/oc';

const props = defineProps<{ bookId: number }>();
const emit = defineEmits<{ changed: [] }>();
const entryDlg = ref(false);
const entrySaving = ref(false);
const entryForm = reactive<Partial<OcWorldEntry>>({
  kind: 'world', key: '', content: '', secondary_keys: '', constant: false,
  selective: false, probability: 100, insertion_order: 100, priority: 50, enabled: true, sort_order: 0,
});

function openEntry(e?: OcWorldEntry) {
  Object.assign(
    entryForm,
    e
      ? { ...e }
      : {
          id: undefined, kind: 'world', key: '', content: '', secondary_keys: '', constant: false,
          selective: false, probability: 100, insertion_order: 100, priority: 50, enabled: true, sort_order: 0,
        },
  );
  entryDlg.value = true;
}

async function saveEntry() {
  if (!props.bookId) return;
  if (!entryForm.key?.trim() || !entryForm.content?.trim()) {
    ElMessage.warning('触发词与内容不能为空');
    return;
  }
  entrySaving.value = true;
  try {
    // camelCase：后端 binding 结构体没有 json tag，snake_case 会被静默丢弃
    await ocApi.saveEntry(props.bookId, {
      id: entryForm.id,
      kind: entryForm.kind,
      key: entryForm.key,
      content: entryForm.content,
      secondaryKeys: entryForm.secondary_keys,
      selective: entryForm.selective,
      constant: entryForm.constant,
      enabled: entryForm.enabled,
      probability: entryForm.probability,
      insertionOrder: entryForm.insertion_order,
      priority: entryForm.priority,
      sortOrder: entryForm.sort_order,
    });
    ElMessage.success('已保存条目');
    entryDlg.value = false;
    emit('changed');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '保存失败');
  } finally {
    entrySaving.value = false;
  }
}

async function removeEntry(e: OcWorldEntry) {
  try {
    await ocApi.deleteEntry(props.bookId, e.id);
    ElMessage.success('已删除');
    emit('changed');
  } catch (err: any) {
    ElMessage.error(err?.response?.data?.message || '删除失败');
  }
}

function entryKindLabel(k: string) {
  return k === 'faction' ? '势力' : k === 'place' ? '地点' : k === 'rule' ? '规则' : k === 'event' ? '事件' : '世界';
}

defineExpose({ open: openEntry, remove: removeEntry });
</script>

<style scoped src="./world.css"></style>
