<template>
    <!-- 测试规则弹窗 -->
    <el-dialog v-model="showTest" title="测试违禁词规则" width="640px">
      <el-form label-width="90px">
        <el-form-item label="匹配方式">
          <el-radio-group v-model="testForm.match_type">
            <el-radio-button value="literal">关键词</el-radio-button>
            <el-radio-button value="regex">正则</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item :label="testForm.match_type === 'regex' ? '正则表达式' : '违禁词'" required>
          <el-input v-model="testForm.pattern" type="textarea" :rows="2" placeholder="输入要测试的关键词或正则" />
        </el-form-item>
        <el-form-item label="动作">
          <el-radio-group v-model="testForm.action">
            <el-radio-button value="mark">标记</el-radio-button>
            <el-radio-button value="delete">删除</el-radio-button>
            <el-radio-button value="replace">替换</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item v-if="testForm.action === 'replace'" label="替换文本">
          <el-input v-model="testForm.replacement" placeholder="替换为指定文本" maxlength="256" />
        </el-form-item>
        <el-form-item label="测试文本" required>
          <el-input v-model="testForm.text" type="textarea" :rows="4" placeholder="粘贴要测试的内容" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showTest = false">关闭</el-button>
        <el-button type="primary" :loading="testing" @click="runTest">测试</el-button>
      </template>

      <el-divider v-if="testResult" content-position="left">测试结果</el-divider>
      <div v-if="testResult" class="test-result">
        <div class="test-line"><span class="test-label">匹配数量：</span><el-tag :type="testResult.match_count > 0 ? 'danger' : 'success'">{{ testResult.match_count }}</el-tag></div>
        <div v-if="testResult.matches && testResult.matches.length" class="test-line">
          <span class="test-label">匹配项：</span>
          <div class="test-matches">
            <el-tag v-for="(m, i) in testResult.matches" :key="i" type="danger" size="small" class="test-match">{{ m }}</el-tag>
          </div>
        </div>
        <div class="test-line">
          <span class="test-label">处理结果：</span>
          <pre class="test-output">{{ testResult.result }}</pre>
        </div>
      </div>
    </el-dialog>
</template>

<script setup lang="ts">
import { ref, reactive } from 'vue';
import { ElMessage } from 'element-plus';
import { adminApi } from '@/api/admin';
import { actionLabel, actionTag } from './badwordHelpers';
const showTest = ref(false);
const testing = ref(false);
const testForm = reactive({ match_type: 'literal', pattern: '', action: 'mark', replacement: '', text: '' });
const testResult = ref<any>(null);
function openTest(row?: any) {
  testForm.match_type = row?.match_type || 'literal';
  testForm.pattern = row?.pattern || '';
  testForm.action = row?.action || 'mark';
  testForm.replacement = row?.replacement || '';
  testForm.text = '';
  testResult.value = null;
  showTest.value = true;
}

async function runTest() {
  if (!testForm.pattern.trim()) { ElMessage.warning('请输入违禁词或正则表达式'); return; }
  if (!testForm.text) { ElMessage.warning('请输入测试文本'); return; }
  testing.value = true;
  try {
    const res = await adminApi.testBadWord({ ...testForm });
    testResult.value = res.data.data;
  } catch (e: any) {
    testResult.value = null;
    ElMessage.error(e?.response?.data?.message || '测试失败');
  }
  testing.value = false;
}
defineExpose({ open: openTest });
</script>

<style scoped src="./badwords.css"></style>
