import { ref, computed, onMounted, onBeforeUnmount, nextTick, type Ref } from 'vue';
import { ElMessage } from 'element-plus';
import { useAuthStore } from '@/stores/auth';
import { readingApi, type ReadingNote } from '@/api/novel/reading';

export interface ReaderNotesContext {
  novelId: () => number;
  chapterNum: () => number;
  chapterTitle: () => string;
  isTrialExceeded: () => boolean;
  renderedHtml: Ref<string>;
  mdContainer: Ref<HTMLElement | null>;
}

/** 阅读页精读系统：书签 / 批注 / 划线高亮 / 选区浮动按钮，自管状态与 DOM 监听。 */
export function useReaderNotes(ctx: ReaderNotesContext) {
  const authStore = useAuthStore();

const myBookmark = ref<ReadingNote | null>(null);
const myAnnotations = ref<ReadingNote[]>([]);
const publicNotes = ref<ReadingNote[]>([]);
const showNotesPanel = ref(false);

/**
 * 本章划线（自己的 + 公开的，按创建时间倒序）。
 * 去重：自己已公开的批注会同时出现在 myAnnotations 与 publicNotes 里，
 * 不去重会出现两条一模一样。
 */
const chapterNotes = computed<ReadingNote[]>(() => {
  const seen = new Set<number>();
  const all: ReadingNote[] = [];
  for (const n of [...myAnnotations.value, ...publicNotes.value]) {
    if (!n.selected_text || seen.has(n.id)) continue;
    seen.add(n.id);
    all.push(n);
  }
  return all.sort((a, b) => (b.created_at || '').localeCompare(a.created_at || ''));
});

/** 点侧栏条目：滚动到正文对应划线并闪一下（找不到就提示，不要静默失败） */
async function focusNote(n: ReadingNote) {
  const el = ctx.mdContainer.value?.querySelector(`mark.note-ann[data-note-id="${n.id}"]`) as HTMLElement | null;
  if (!el) {
    ElMessage.warning('正文里没找到这条划线（可能改写后文本已变化）');
    return;
  }
  el.scrollIntoView({ block: 'center', behavior: 'smooth' });
  el.classList.add('is-flash');
  window.setTimeout(() => el.classList.remove('is-flash'), 1400);
}

const showBookmarkDialog = ref(false);
const bookmarkContent = ref('');
const bookmarkPublic = ref(false);
const showAnnotationDialog = ref(false);
const annotationSelection = ref('');
const annotationContent = ref('');
const annotationPublic = ref(false);
const showNoteDetail = ref(false);
const detailNote = ref<ReadingNote | null>(null);
const detailContent = ref('');
const detailPublic = ref(false);
const savingNote = ref(false);

// 是否已选中正文文字（批注按钮可用）
// window.getSelection() 不是响应式数据，Vue computed 不会因选区变化自动重算，
// 按钮会一直停在旧的 disabled 状态 → 用 selectionTick 作为显式重算信号。
const selectionTick = ref(0);
// 缓存最近一次有效选区：某些浏览器点击工具条按钮（mousedown）会清空 selection，
// 此时仍能凭缓存打开批注框，避免「明明选了字却提示先选中文字」。
const lastNoteSelection = ref<{ text: string; inMd: boolean } | null>(null);
function captureNoteSelection() {
  const sel = window.getSelection?.();
  const txt = sel?.toString()?.trim() || '';
  if (txt && ctx.mdContainer.value?.contains(sel!.anchorNode)) {
    lastNoteSelection.value = { text: txt, inMd: true };
  }
}
const hasSelection = computed(() => {
  selectionTick.value; // 依赖：mouseup / selectionchange 时递增
  const sel = window.getSelection?.();
  const txt = sel?.toString()?.trim();
  return !!txt && !!ctx.mdContainer.value && ctx.mdContainer.value.contains(sel!.anchorNode);
});

// ====== 选区浮动批注按钮 ======
// 用户用光标/手指拉取选中正文中的一段文字后，在选区旁弹出「批注」按钮，
// 点击即打开批注弹窗（无需到顶部工具栏找灰色按钮）。
const showAnnoFloat = ref(false);
const annoFloatPos = ref({ x: 0, y: 0 });

// 键盘/辅助技术改变选区时也要触发重算与浮动按钮刷新
function onSelectionChange() {
  selectionTick.value++;
  captureNoteSelection();
  updateAnnoFloat();
}

function updateAnnoFloat() {
  // 触发 hasSelection 重算（选区可能刚变化）
  selectionTick.value++;
  const sel = window.getSelection?.();
  const txt = sel?.toString()?.trim();
  if (!txt || !ctx.mdContainer.value || !ctx.mdContainer.value.contains(sel!.anchorNode)) {
    showAnnoFloat.value = false;
    return;
  }
  try {
    const range = sel!.getRangeAt(0);
    const rect = range.getBoundingClientRect();
    // 选区上方：x 对齐选区末尾，y 在选区上方 8px
    let x = rect.right;
    let y = rect.top - 8;
    // 超出视口右/上边缘时折回，保证按钮可见
    if (x > window.innerWidth - 90) x = rect.left - 8;
    if (y < 70) y = rect.bottom + 10; // 顶部 70px 为工具栏区域
    annoFloatPos.value = { x: Math.max(8, x), y: Math.max(70, y) };
    showAnnoFloat.value = true;
  } catch {
    showAnnoFloat.value = false;
  }
}

function onReaderMouseUp(e: MouseEvent) {
  // 点击批注划线等非选区操作不弹出
  if ((e.target as HTMLElement)?.closest?.('mark.note-ann')) return;
  // 稍作延迟，等待浏览器确定选区
  setTimeout(() => {
    captureNoteSelection();
    updateAnnoFloat();
  }, 20);
}
function onAnnoFloatClick() {
  showAnnoFloat.value = false;
  openAnnotationDialog();
}

// 点击页面其他区域时收起浮动按钮（正文容器外）
function onGlobalMouseDown() {
  showAnnoFloat.value = false;
}
function formatNoteTime(iso?: string) {
  if (!iso) return '';
  const d = new Date(iso);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')} ${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
}

// 加载本章我的书签/批注 + 公开批注，并注入高亮
async function loadNotes() {
  try {
    if (authStore.isLoggedIn) {
      const [mineRes, pubRes] = await Promise.all([
        readingApi.listMine({ novel_id: ctx.novelId(), chapter_number: ctx.chapterNum() }),
        readingApi.listPublic({ novel_id: ctx.novelId(), chapter_number: ctx.chapterNum() }),
      ]);
      const mine = mineRes.data.data || [];
      myBookmark.value = mine.find((n: ReadingNote) => n.type === 'bookmark') || null;
      myAnnotations.value = mine.filter((n: ReadingNote) => n.type === 'annotation');
      publicNotes.value = pubRes.data.data || [];
    } else {
      const pubRes = await readingApi.listPublic({ novel_id: ctx.novelId(), chapter_number: ctx.chapterNum() });
      publicNotes.value = pubRes.data.data || [];
      myBookmark.value = null;
      myAnnotations.value = [];
    }
  } catch {
    publicNotes.value = [];
    myAnnotations.value = [];
    myBookmark.value = null;
  }
  await nextTick();
  applyNoteHighlights();
}

// 在渲染后的正文中注入 <mark> 划线（每笔记标第一个匹配片段）
// 划线批注语义：选中某句子 → 生成下划线标记；公开批注对所有人可见，
// 点击划线可查看「批注内容 + 批注人 + 时间」（悬浮 title 也显示批注人）。
function applyNoteHighlights() {
  const root = ctx.mdContainer.value;
  if (!root) return;
  // 清除旧标记（还原文本）
  root.querySelectorAll('mark.note-ann').forEach((el) => {
    const parent = el.parentNode;
    if (parent) {
      parent.replaceChild(document.createTextNode(el.textContent || ''), el);
      parent.normalize();
    }
  });
  const anns = [...myAnnotations.value, ...publicNotes.value];
  // 同一段文字在本章可能出现多次（例如"他笑了"）：只取第一处会导致两条不同批注
  // 叠在同一个位置、后面那条把前面那条顶掉。这里按出现次序依次落位。
  const usedCount = new Map<string, number>();
  for (const n of anns) {
    const target = (n.selected_text || '').trim();
    if (!target) continue;
    const nth = usedCount.get(target) ?? 0;
    usedCount.set(target, nth + 1);

    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    let node: Text | null;
    let remain = nth; // 跳过前面 nth 处
    while ((node = walker.nextNode() as Text | null)) {
      let from = 0;
      let idx = -1;
      // 单个文本节点里也可能出现多次
      for (;;) {
        const found = node.textContent?.indexOf(target, from) ?? -1;
        if (found < 0) break;
        if (remain === 0) { idx = found; break; }
        remain -= 1;
        from = found + target.length;
      }
      if (idx < 0) continue;
      const range = document.createRange();
      range.setStart(node, idx);
      range.setEnd(node, idx + target.length);
      const mark = document.createElement('mark');
      mark.className = 'note-ann' + (n.user_id === authStore.user?.id ? ' note-mine' : ' note-public');
      mark.dataset.noteId = String(n.id);
      // 划线悬浮提示：公开批注显示批注人，私有批注标注"仅自己可见"
      const who = n.username || '匿名用户';
      mark.title = n.visibility === 'public'
        ? `✏️ ${who} 的公开批注（点击查看）`
        : `✏️ ${who} 的批注（仅自己可见）`;
      mark.textContent = target;
      try {
        range.deleteContents();
        range.insertNode(mark);
      } catch { /* 忽略单个失败 */ }
      break;
    }
  }
}

// 正文点击委托：点中批注高亮 → 打开详情
function onMdClick(e: MouseEvent) {
  const el = e.target as HTMLElement;
  const mark = el.closest?.('mark.note-ann') as HTMLElement | null;
  if (!mark) return;
  const id = Number(mark.dataset.noteId);
  const note = [...myAnnotations.value, ...publicNotes.value].find((n) => n.id === id);
  if (!note) return;
  detailNote.value = note;
  detailContent.value = note.content || '';
  detailPublic.value = note.visibility === 'public';
  showNoteDetail.value = true;
}

// 书签：已收藏则删除，未收藏则弹窗
function toggleBookmark() {
  if (myBookmark.value) {
    readingApi.remove(myBookmark.value.id).then(() => {
      myBookmark.value = null;
      ElMessage.success('已取消书签');
    }).catch(() => ElMessage.error('操作失败'));
    return;
  }
  bookmarkContent.value = '';
  bookmarkPublic.value = false;
  showBookmarkDialog.value = true;
}

async function saveBookmark() {
  savingNote.value = true;
  try {
    await readingApi.create({
      novel_id: ctx.novelId(), chapter_number: ctx.chapterNum(), type: 'bookmark',
      content: bookmarkContent.value, visibility: bookmarkPublic.value ? 'public' : 'private',
    });
    ElMessage.success('书签已保存');
    showBookmarkDialog.value = false;
    await loadNotes();
  } catch { ElMessage.error('保存失败'); }
  finally { savingNote.value = false; }
}

function openAnnotationDialog() {
  const sel = window.getSelection?.();
  let txt = sel?.toString()?.trim() || '';
  let inMd = !!txt && !!ctx.mdContainer.value?.contains(sel!.anchorNode);
  // 缓存兜底：点击工具条按钮时若 selection 被清空，用最近一次有效选区
  if ((!txt || !inMd) && lastNoteSelection.value) {
    txt = lastNoteSelection.value.text;
    inMd = true;
  }
  if (!txt || !inMd) {
    ElMessage.warning('请先在正文中选中文字，再点「批注」');
    return;
  }
  annotationSelection.value = txt;
  annotationContent.value = '';
  annotationPublic.value = false;
  showAnnotationDialog.value = true;
}

async function saveAnnotation() {
  if (!annotationContent.value.trim()) { ElMessage.warning('请填写批注内容'); return; }
  savingNote.value = true;
  try {
    await readingApi.create({
      novel_id: ctx.novelId(), chapter_number: ctx.chapterNum(), type: 'annotation',
      content: annotationContent.value, selected_text: annotationSelection.value,
      visibility: annotationPublic.value ? 'public' : 'private',
    });
    ElMessage.success('批注已保存');
    showAnnotationDialog.value = false;
    await loadNotes();
  } catch { ElMessage.error('保存失败'); }
  finally { savingNote.value = false; }
}

async function updateDetailNote() {
  if (!detailNote.value) return;
  savingNote.value = true;
  try {
    await readingApi.update(detailNote.value.id, {
      content: detailContent.value,
      visibility: detailPublic.value ? 'public' : 'private',
    });
    ElMessage.success('已更新');
    showNoteDetail.value = false;
    await loadNotes();
  } catch { ElMessage.error('更新失败'); }
  finally { savingNote.value = false; }
}

async function deleteDetailNote() {
  if (!detailNote.value) return;
  try {
    await readingApi.remove(detailNote.value.id);
    ElMessage.success('已删除');
    showNoteDetail.value = false;
    await loadNotes();
  } catch { ElMessage.error('删除失败'); }
}

  onMounted(() => {
    document.addEventListener('mouseup', onReaderMouseUp);
    document.addEventListener('mousedown', onGlobalMouseDown);
    document.addEventListener('selectionchange', onSelectionChange);
  });
  onBeforeUnmount(() => {
    document.removeEventListener('mouseup', onReaderMouseUp);
    document.removeEventListener('mousedown', onGlobalMouseDown);
    document.removeEventListener('selectionchange', onSelectionChange);
  });

  return {
    myBookmark, myAnnotations, publicNotes, showNotesPanel, chapterNotes, focusNote,
    showBookmarkDialog, bookmarkContent, bookmarkPublic,
    showAnnotationDialog, annotationSelection, annotationContent, annotationPublic,
    showNoteDetail, detailNote, detailContent, detailPublic, savingNote,
    hasSelection, lastNoteSelection, showAnnoFloat, annoFloatPos, onAnnoFloatClick,
    formatNoteTime, loadNotes, onMdClick, toggleBookmark, saveBookmark,
    openAnnotationDialog, saveAnnotation, updateDetailNote, deleteDetailNote,
  };
}
