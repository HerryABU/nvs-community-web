/**
 * 正文内嵌投票块渲染。
 *
 * 作者从编辑器「插入投票」后，正文里写入占位符 `[[poll:123]]`。
 * Markdown 渲染成 HTML 后，这里扫描占位符节点，替换成挂载点并
 * 用 createApp 渲染 PollCard（保留投票交互，而不是静态 HTML）。
 *
 * 与 renderMermaidBlocks / renderChemfigBlocks 同为「渲染后后处理」范式。
 */

import { createApp, h, type App } from 'vue';
import PollCard from '@/components/poll/PollCard.vue';

const PLACEHOLDER_RE = /^\s*\[\[poll:(\d+)\]\]\s*$/;
const mounted = new WeakMap<HTMLElement, App>();

/**
 * 在容器内把所有 `[[poll:ID]]` 占位段落替换成可交互的投票卡。
 * 重复调用安全：已处理过的挂载点会先卸载，避免内存泄漏。
 */
export function renderPollBlocks(container: HTMLElement, authorId?: number) {
  // 先清掉旧挂载（内容重新渲染时）
  container.querySelectorAll<HTMLElement>('[data-poll-mount]').forEach((el) => {
    mounted.get(el)?.unmount();
    mounted.delete(el);
  });

  // Cherry 会把独立成行的占位符包成 <p>；也可能作为文本节点散落
  const candidates = Array.from(container.querySelectorAll<HTMLElement>('p, div, span'));
  for (const el of candidates) {
    // 只处理叶子节点，避免重复处理父容器
    if (el.querySelector('p, div, span, [data-poll-mount]')) continue;
    const m = el.textContent?.match(PLACEHOLDER_RE);
    if (!m) continue;
    const pollId = Number(m[1]);
    if (!pollId) continue;

    const mount = document.createElement('div');
    mount.className = 'inline-poll-block';
    mount.dataset.pollMount = String(pollId);
    const app = createApp({
      render() {
        return h(PollCard, { id: pollId, authorId });
      },
    });
    app.mount(mount);
    mounted.set(mount, app);
    el.replaceWith(mount);
  }
}

/** 卸载容器内所有投票卡（组件销毁时调用） */
export function disposePollBlocks(container: HTMLElement | null) {
  if (!container) return;
  container.querySelectorAll<HTMLElement>('[data-poll-mount]').forEach((el) => {
    mounted.get(el)?.unmount();
    mounted.delete(el);
  });
}
