<template>
    <!-- 章节目录抽屉 -->
    <el-drawer
      v-model="drawerVisible"
      title="目录"
      direction="ltr"
      size="320px"
      :with-header="true"
      class="toc-drawer"
    >
      <div class="toc-header-info">
        <span>{{ novelTitle }}</span>
        <span class="toc-count">共 {{ chapters.length }} 章</span>
      </div>
      <div v-loading="tocLoading" class="toc-list">
        <div
          v-for="ch in chapters"
          :key="ch.chapter_number"
          class="toc-item"
          :class="{ active: ch.chapter_number === chapterNum }"
          @click="jumpToChapter(ch.chapter_number)"
        >
          <span class="toc-num">第{{ ch.chapter_number }}章</span>
          <span class="toc-title">{{ ch.title }}</span>
          <span v-if="ch.author_name" class="toc-author">@{{ ch.author_name }}</span>
        </div>
        <el-empty v-if="!tocLoading && chapters.length === 0" description="暂无章节" :image-size="60" />
      </div>
    </el-drawer>

</template>

<script setup lang="ts">
import { ref, computed, watch, nextTick } from 'vue';
import type { Chapter } from '@/api/novel';

const props = defineProps<{
  visible: boolean;
  chapters: Chapter[];
  tocLoading: boolean;
  chapterNum: number;
  novelTitle: string;
}>();
const emit = defineEmits<{ 'update:visible': [v: boolean]; jump: [num: number] }>();

const drawerVisible = computed({
  get: () => props.visible,
  set: (v: boolean) => emit('update:visible', v),
});

function scrollToActiveChapter() {
  const el = document.querySelector('.toc-item.active');
  if (el) el.scrollIntoView({ block: 'center' });
}
function jumpToChapter(num: number) {
  emit('jump', num);
}
watch(() => props.visible, async (v) => {
  if (v) { await nextTick(); scrollToActiveChapter(); }
});
</script>

<style scoped src="./reader.css"></style>
