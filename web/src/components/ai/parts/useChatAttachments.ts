import { ref } from 'vue';
import { ElMessage } from 'element-plus';
import { uploadChatAttachment, type ChatAttachment } from '@/api/ai/aiHub';

/** AI 对话附件选择、体积校验与列表管理，自管状态。 */
export function useChatAttachments() {
const attachments = ref<ChatAttachment[]>([]);
const uploading = ref(false);
const fileInputRef = ref<HTMLInputElement>();
const ATTACH_ACCEPT = '.png,.jpg,.jpeg,.webp,.gif,.pdf,.docx,.doc,.txt,.md,.csv,.json,.xlsx,.pptx';
const IMAGE_MAX = 10 * 1024 * 1024;
const FILE_MAX = 20 * 1024 * 1024;

function pickFiles() {
  fileInputRef.value?.click();
}

async function onFilesPicked(e: Event) {
  const input = e.target as HTMLInputElement;
  const files = Array.from(input.files || []);
  input.value = ''; // 允许重复选择同一文件
  if (!files.length) return;
  for (const f of files) {
    if (attachments.value.length >= 10) {
      ElMessage.warning('单次最多带 10 个附件');
      break;
    }
    const isImg = /^image\//.test(f.type) || /\.(png|jpe?g|webp|gif)$/i.test(f.name);
    const limit = isImg ? IMAGE_MAX : FILE_MAX;
    if (f.size > limit) {
      ElMessage.warning(`${f.name} 超过 ${limit >> 20}MB，已跳过`);
      continue;
    }
    uploading.value = true;
    try {
      const res = await uploadChatAttachment(f);
      if (res.data.code === 0 && res.data.data) {
        attachments.value.push(res.data.data);
      }
    } catch (err: any) {
      ElMessage.error(err?.response?.data?.message || `${f.name} 上传失败`);
    } finally {
      uploading.value = false;
    }
  }
}

function removeAttachment(i: number) {
  attachments.value.splice(i, 1);
}

function fmtSize(n?: number) {
  if (!n) return '';
  return n > 1024 * 1024 ? `${(n / 1024 / 1024).toFixed(1)}MB` : `${Math.max(1, Math.round(n / 1024))}KB`;
}
  return { ATTACH_ACCEPT, attachments, uploading, fileInputRef, pickFiles, onFilesPicked, removeAttachment, fmtSize };
}
