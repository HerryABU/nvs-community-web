<template>
    <!-- 新增/编辑规则弹窗 -->
    <el-dialog v-model="showDialog" :title="editingId ? '编辑违禁词' : '新增违禁词'" width="600px">
      <el-form :model="form" label-width="90px">
        <el-form-item label="规则名称" required>
          <el-input v-model="form.name" placeholder="如：涉赌广告词" maxlength="128" />
        </el-form-item>
        <el-form-item label="匹配方式">
          <el-radio-group v-model="form.match_type">
            <el-radio-button value="literal">关键词（字面匹配）</el-radio-button>
            <el-radio-button value="regex">正则表达式</el-radio-button>
          </el-radio-group>
          <div class="hint-text">「关键词」= 填词即用，自动转义正则元字符；「正则」= Go RE2 语法，支持 (?i)、(?m)、\p{Han} 等。</div>
        </el-form-item>
        <el-form-item :label="form.match_type === 'regex' ? '正则表达式' : '违禁词'" required>
          <el-input v-model="form.pattern" type="textarea" :rows="3" :placeholder="form.match_type === 'regex' ? '如：(?i)casino|赌博' : '如：违禁词' " />
        </el-form-item>
        <el-form-item label="动作">
          <el-radio-group v-model="form.action">
            <el-radio-button value="mark">标记（待审）</el-radio-button>
            <el-radio-button value="delete">删除</el-radio-button>
            <el-radio-button value="replace">替换</el-radio-button>
          </el-radio-group>
          <div class="hint-text">「标记」= 内容正常发布但进入待审列表，由管理员处理；「删除」= 删除匹配内容；「替换」= 替换为下方文本。</div>
        </el-form-item>
        <el-form-item v-if="form.action === 'replace'" label="替换文本" required>
          <el-input v-model="form.replacement" placeholder="替换为指定文本（如：***）" maxlength="256" />
        </el-form-item>
        <el-form-item label="适用范围">
          <el-checkbox-group v-model="form.scopeList">
            <el-checkbox value="chapter">章节</el-checkbox>
            <el-checkbox value="comment">评论</el-checkbox>
            <el-checkbox value="forum">论坛</el-checkbox>
            <el-checkbox value="blog">博客</el-checkbox>
            <el-checkbox value="feed">动态</el-checkbox>
          </el-checkbox-group>
          <div class="hint-text">不选或全选模块 = 全部内容生效。</div>
        </el-form-item>
        <el-form-item label="话题范围">
          <el-checkbox-group v-model="form.scopeList">
            <el-checkbox value="topic:二次元区">二次元区</el-checkbox>
            <el-checkbox value="topic:二次元同人区">二次元同人区</el-checkbox>
            <el-checkbox value="topic:政治文学区">键政 / 政治文学区</el-checkbox>
            <el-checkbox value="topic:饭圈">饭圈</el-checkbox>
          </el-checkbox-group>
          <div class="hint-text">只在勾选的话题语境下生效——用于「饭圈 / 键政征用正常词」这类同一词不同语境的场景。与模块范围同时勾选时，命中任一即生效。</div>
        </el-form-item>
        <el-form-item label="启用">
          <el-switch v-model="form.enabled" />
        </el-form-item>
        <el-form-item label="说明">
          <el-input v-model="form.description" type="textarea" :rows="2" placeholder="可选：规则用途说明" />
        </el-form-item>
        <el-form-item label="分类">
          <el-select v-model="form.category" size="default" filterable allow-create default-first-option placeholder="选择或输入分类" style="width: 100%">
            <el-option v-for="c in presetCategories" :key="c" :label="c" :value="c" />
          </el-select>
        </el-form-item>
        <el-form-item label="组合标签">
          <el-input v-model="form.tags" placeholder="可选：逗号分隔的二次分类标签，如 涉政,引流" maxlength="255" />
          <div class="hint-text">用于对「不同类型的违规组合」做二次归类（如「政治+暴力」→ 高危组合），导入导出 JSON 时一并携带。</div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showDialog = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submitWord">
          {{ editingId ? '保存' : '创建' }}
        </el-button>
      </template>
    </el-dialog>
</template>

<script setup lang="ts">
import { ref, reactive } from 'vue';
import { ElMessage } from 'element-plus';
import { adminApi } from '@/api/admin';
const emit = defineEmits<{ changed: [] }>();
const presetCategories = ['政治', '色情', '暴力', '赌博', '诈骗', '广告', '违禁品', '辱骂', '其他'];
const showDialog = ref(false);
const editingId = ref<number | null>(null);
const submitting = ref(false);
const form = reactive({ name: '', category: '', tags: '', match_type: 'literal', pattern: '', action: 'mark', replacement: '', scopeList: [] as string[], enabled: true, description: '' });
const ALL_MODULE_SCOPES = ['chapter', 'comment', 'forum', 'blog', 'feed'];
function scopeToForm(row: any) {
  if (!row.scope || row.scope === 'all') return [...ALL_MODULE_SCOPES];
  return (row.scope || '').split(',').filter(Boolean);
}
function formToScope(list: string[]) {
  const topics = list.filter((s) => s.startsWith('topic:'));
  const modules = list.filter((s) => !s.startsWith('topic:'));
  // 只有模块全选且没勾话题才算 all；带话题时必须显式保存
  if (topics.length === 0 && (modules.length === 0 || modules.length === ALL_MODULE_SCOPES.length)) return 'all';
  return list.join(',');
}

function openAdd() {
  editingId.value = null;
  form.name = '';
  form.category = '';
  form.tags = '';
  form.match_type = 'literal';
  form.pattern = '';
  form.action = 'mark';
  form.replacement = '';
  form.scopeList = [];
  form.enabled = true;
  form.description = '';
  showDialog.value = true;
}

function openEdit(row: any) {
  editingId.value = row.id;
  form.name = row.name || '';
  form.category = row.category || '';
  form.tags = row.tags || '';
  form.match_type = row.match_type || 'literal';
  form.pattern = row.pattern || '';
  form.action = row.action || 'mark';
  form.replacement = row.replacement || '';
  form.scopeList = scopeToForm(row);
  form.enabled = !!row.enabled;
  form.description = row.description || '';
  showDialog.value = true;
}

async function submitWord() {
  if (!form.name.trim()) { ElMessage.warning('请填写规则名称'); return; }
  if (!form.pattern.trim()) { ElMessage.warning('请填写违禁词或正则表达式'); return; }
  if (form.action === 'replace' && !form.replacement.trim()) { ElMessage.warning('替换动作必须填写替换文本'); return; }
  submitting.value = true;
  const payload = {
    name: form.name,
    category: form.category || '其他',
    tags: form.tags,
    match_type: form.match_type,
    pattern: form.pattern,
    action: form.action,
    replacement: form.replacement,
    scope: formToScope(form.scopeList),
    enabled: form.enabled,
    description: form.description,
  };
  try {
    if (editingId.value) {
      await adminApi.updateBadWord(editingId.value, payload);
      ElMessage.success('规则已更新');
    } else {
      await adminApi.createBadWord(payload);
      ElMessage.success('规则已创建，已即时生效');
    }
    showDialog.value = false;
    emit('changed');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '操作失败');
  }
  submitting.value = false;
}
defineExpose({ openAdd, openEdit });
</script>

<style scoped src="./badwords.css"></style>
