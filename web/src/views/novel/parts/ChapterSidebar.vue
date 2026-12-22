<template>
        <div class="ce-sidebar-header">
          <span>章节列表</span>
          <el-button size="small" type="primary" circle @click="emit('add')">
            <el-icon><Plus /></el-icon>
          </el-button>
        </div>
        <div class="ce-chapter-list">
          <div
            v-for="ch in chapters"
            :key="ch.chapter_number"
            :class="['ce-chapter-item', { active: currentNum === ch.chapter_number }]"
            @click="emit('switch-chapter', ch.chapter_number)"
          >
            <span class="ce-ch-num">{{ ch.chapter_number }}</span>
            <span class="ce-ch-title">{{ ch.title || '无标题' }}</span>
            <el-tag
              v-if="ch.status && ch.status !== 'published'"
              size="small"
              :type="chapterStatusType(ch.status)"
              class="ce-ch-status"
            >{{ chapterStatusLabel(ch.status) }}</el-tag>
            <span class="ce-ch-words">{{ ch.word_count }}字</span>
            <el-popconfirm
              title="确认删除此章节？"
              @confirm="emit('delete-chapter', ch.chapter_number)"
            >
              <template #reference>
                <el-button size="small" text type="danger" class="ce-ch-del">
                  <el-icon><Delete /></el-icon>
                </el-button>
              </template>
            </el-popconfirm>
          </div>
        </div>
</template>

<script setup lang="ts">
import { Plus, Delete } from '@element-plus/icons-vue';
import { chapterStatusLabel, chapterStatusType, type Chapter } from '@/api/collab';

defineProps<{
  chapters: Chapter[];
  currentNum: number;
  isMobile: boolean;
  sidebarOpen: boolean;
}>();
const emit = defineEmits<{
  'update:sidebarOpen': [v: boolean];
  add: [];
  'switch-chapter': [num: number];
  'delete-chapter': [num: number];
}>();
</script>

<style scoped src="./chapter-editor.css"></style>
