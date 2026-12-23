<template>
    <!-- 形象图新增/编辑 -->
    <el-dialog v-model="artDlg" :title="artForm.id ? '编辑形象图' : `给「${artChar?.name || ''}」添加形象图`" width="560px">
      <el-form label-width="88px">
        <el-form-item label="图片地址" required>
          <el-input v-model="artForm.url" placeholder="/uploads/… 或 http(s) 图片链接" />
        </el-form-item>
        <el-form-item label="AI 生成">
          <el-button size="small" :loading="artGen" @click="genArt">按角色的样子与性格生成一张</el-button>
          <span class="wd-mute" style="margin-left: 8px">会填进上面的地址，可再改</span>
        </el-form-item>
        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item label="标题"><el-input v-model="artForm.title" maxlength="60" placeholder="如：夏日常服" /></el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="分类">
              <el-select v-model="artForm.kind" style="width: 100%">
                <el-option label="立绘" value="portrait" />
                <el-option label="表情 / 半身" value="emote" />
                <el-option label="设定参考（三视图/服饰）" value="ref" />
                <el-option label="场景 / 同人" value="scene" />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item label="强调特征">
          <el-input v-model="artForm.traits" maxlength="240" placeholder="这张图重点呈现的外貌特征：银发、断角、左眼疤…" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="artForm.note" type="textarea" :rows="2" maxlength="1000" placeholder="画师 / 授权 / 使用限制" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="artDlg = false">取消</el-button>
        <el-button type="primary" :loading="artSaving" @click="saveArt">保存</el-button>
      </template>
    </el-dialog>
</template>

<script setup lang="ts">
import { ref, reactive } from 'vue';
import { ElMessage } from 'element-plus';
import api from '@/api/index';
import { ocApi, type OcCharacter, type OcCharacterArt } from '@/api/oc';

const props = defineProps<{ token: string }>();
const emit = defineEmits<{ changed: [] }>();
function kindLabel(k: string) {
  return k === 'emote' ? '表情' : k === 'ref' ? '设定参考' : k === 'scene' ? '场景' : '立绘';
}

const artDlg = ref(false);
const artSaving = ref(false);
const artGen = ref(false);
const artChar = ref<OcCharacter | null>(null);
const artForm = reactive<Partial<OcCharacterArt>>({ url: '', title: '', kind: 'portrait', traits: '', note: '', sort: 0 });

function openArt(c: OcCharacter, a?: OcCharacterArt) {
  if (!c) return;
  artChar.value = c;
  Object.assign(
    artForm,
    a
      ? { ...a }
      : { id: undefined, url: '', title: '', kind: 'portrait', traits: c.species_traits || '', note: '', sort: 0, character_id: c.id },
  );
  artDlg.value = true;
}

async function genArt() {
  const c = artChar.value;
  if (!c) return;
  artGen.value = true;
  try {
    const prompt = [
      c.oc_kind === 'furry' ? `furry 兽人角色，物种 ${c.species || ''}，动物特征 ${c.species_traits || ''}` : '原创角色立绘',
      c.appearance || '',
      c.persona ? `性格气质：${c.persona}` : '',
      '全身立绘，设定稿风格，干净背景',
    ]
      .filter(Boolean)
      .join('；');
    const res = await api.post<{ code: number; data: { images?: string[] } }>('/ai/image', {
      prompt,
      ratio: '3:4',
      n: 1,
    });
    const imgs = res.data?.data?.images || [];
    if (res.data.code === 0 && imgs.length) {
      artForm.url = imgs[0];
      ElMessage.success('已生成，记得点保存');
    } else {
      ElMessage.error('生成失败');
    }
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '生成失败');
  } finally {
    artGen.value = false;
  }
}

async function saveArt() {
  const c = artChar.value;
  if (!c) return;
  if (!artForm.url?.trim()) {
    ElMessage.warning('请填写图片地址或先 AI 生成');
    return;
  }
  artSaving.value = true;
  try {
    const payload = {
      url: artForm.url,
      title: artForm.title || '',
      kind: artForm.kind || 'portrait',
      traits: artForm.traits || '',
      note: artForm.note || '',
      sort: artForm.sort || 0,
    };
    if (artForm.id) await ocApi.updateCharacterArt(artForm.id, payload);
    else await ocApi.createCharacterArt(c.id, payload);
    ElMessage.success('已保存');
    artDlg.value = false;
    emit('changed');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '保存失败');
  } finally {
    artSaving.value = false;
  }
}

async function removeArt(a: OcCharacterArt) {
  try {
    await ocApi.deleteCharacterArt(a.id);
    ElMessage.success('已删除');
    emit('changed');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '删除失败');
  }
}


// ---------- 世界书 + 条目 ----------
defineExpose({ open: openArt, remove: removeArt });
</script>

<style scoped src="./world.css"></style>
