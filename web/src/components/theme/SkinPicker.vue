<script setup lang="ts">
/**
 * SkinPicker 界面风格选择器（Vista Aero / 经典 / 毛玻璃）。
 *
 * 三张卡片各自用纯 CSS 画出「同一张卡片在三种风格下长什么样」，
 * 不做真实截图——主题切换时预览也不会失真。
 */
import { computed } from 'vue';
import type { SkinName } from '@/api/home/theme';

const props = withDefaults(
  defineProps<{
    modelValue: SkinName;
    /** 是否显示「跟随站点默认」选项（个人中心用；后台设默认值时关闭） */
    allowFollow?: boolean;
    /** 用户是否已显式选择过（false 表示当前跟随站点） */
    chosen?: boolean;
  }>(),
  { allowFollow: false, chosen: true },
);

const emit = defineEmits<{
  (e: 'update:modelValue', v: SkinName): void;
  (e: 'follow'): void;
}>();

const skins: Array<{ key: SkinName; label: string; desc: string }> = [
  { key: 'vista', label: 'Vista Aero', desc: '圆角 + 柔和阴影，轻盈通透' },
  { key: 'classic', label: '经典', desc: '直角 + 传统配色，沉稳利落' },
  { key: 'glass', label: '毛玻璃', desc: '半透明 + 背景虚化，层次更厚' },
];

const current = computed(() => props.modelValue);

function pick(k: SkinName) {
  emit('update:modelValue', k);
}
</script>

<template>
  <div class="skin-picker">
    <button
      v-for="s in skins"
      :key="s.key"
      type="button"
      class="skin-card"
      :class="{ 'is-active': chosen && current === s.key }"
      @click="pick(s.key)"
    >
      <div class="skin-preview" :class="`is-${s.key}`">
        <span class="sp-bar" />
        <span class="sp-box" />
        <span class="sp-line" />
        <span class="sp-line short" />
      </div>
      <div class="skin-name">{{ s.label }}</div>
      <div class="skin-desc">{{ s.desc }}</div>
    </button>

    <button
      v-if="allowFollow"
      type="button"
      class="skin-card is-follow"
      :class="{ 'is-active': !chosen }"
      @click="emit('follow')"
    >
      <div class="skin-preview is-follow-preview">
        <span class="sp-follow">跟随站点</span>
      </div>
      <div class="skin-name">跟随站点</div>
      <div class="skin-desc">站长改了风格，你也跟着变</div>
    </button>
  </div>
</template>

<style scoped>
.skin-picker {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
  gap: 12px;
}
.skin-card {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 10px;
  border: 2px solid var(--border-color);
  border-radius: var(--radius-md, 12px);
  background: var(--bg-card);
  cursor: pointer;
  text-align: left;
  transition: border-color 0.18s, box-shadow 0.18s, transform 0.18s;
}
.skin-card:hover {
  border-color: var(--primary-light);
  transform: translateY(-2px);
}
.skin-card.is-active {
  border-color: var(--primary-color);
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--primary-color) 18%, transparent);
}

/* 预览图：同一张「卡片」在三种风格下的样子 */
.skin-preview {
  position: relative;
  height: 72px;
  border-radius: 8px;
  overflow: hidden;
  background: var(--bg-soft);
}
.sp-bar {
  position: absolute;
  inset: 0 0 auto 0;
  height: 14px;
  background: var(--primary-color);
  opacity: 0.85;
}
.sp-box {
  position: absolute;
  left: 10px;
  right: 10px;
  top: 22px;
  height: 38px;
  background: var(--bg-card);
}
.sp-line {
  position: absolute;
  left: 16px;
  right: 16px;
  top: 34px;
  height: 5px;
  border-radius: 3px;
  background: var(--text-muted);
  opacity: 0.45;
}
.sp-line.short {
  right: 55%;
  top: 46px;
}

/* Vista Aero：圆角 + 阴影 */
.is-vista .sp-box {
  border-radius: 10px;
  box-shadow: 0 4px 12px rgba(0, 0, 0, 0.14);
}
/* 经典：直角 + 1px 边框，无阴影 */
.is-classic .sp-box {
  border-radius: 0;
  border: 1px solid #c3ccd8;
  box-shadow: none;
}
.is-classic .sp-line {
  border-radius: 0;
}
/* 毛玻璃：半透明 + 模糊底纹 */
.is-glass .skin-preview {
  background:
    radial-gradient(60px circle at 20% 30%, rgba(122, 138, 255, 0.65), transparent 70%),
    radial-gradient(70px circle at 80% 80%, rgba(120, 220, 232, 0.6), transparent 70%),
    #eef2ff;
}
.is-glass .sp-box {
  border-radius: 14px;
  background: rgba(255, 255, 255, 0.55);
  border: 1px solid rgba(255, 255, 255, 0.7);
  backdrop-filter: blur(6px);
  -webkit-backdrop-filter: blur(6px);
}
.is-follow-preview {
  display: flex;
  align-items: center;
  justify-content: center;
}
.sp-follow {
  font-size: 12px;
  color: var(--text-light);
  border: 1px dashed var(--border-color);
  border-radius: 6px;
  padding: 4px 10px;
}

.skin-name {
  font-size: 13px;
  font-weight: 600;
  color: var(--text-color);
}
.skin-desc {
  font-size: 12px;
  line-height: 1.5;
  color: var(--text-light);
}

@media (max-width: 767px) {
  .skin-picker {
    grid-template-columns: 1fr 1fr;
  }
}
</style>
