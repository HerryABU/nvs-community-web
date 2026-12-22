export function kindLabel(kind: string) {
  const map: Record<string, string> = { chat: '对话', image: '绘画', video: '视频' };
  return map[kind] || kind;
}
export function kindTag(kind: string) {
  const map: Record<string, string> = { chat: 'primary', image: 'success', video: 'warning' };
  return (map[kind] as any) || 'info';
}
export function kindHint(kind: string) {
  const map: Record<string, string> = {
    chat: '按 tokens 计费：流式对话 / 编辑区 AI 助手（/chat/completions）',
    image: '按次计费：同步出图（/images/generations），成功才扣款',
    video: '按次计费：异步任务（/videos 提交 + 查询），提交即扣款、失败退款',
  };
  return map[kind] || '';
}

// ---------- 拉取结果：按需显示的列 ----------
// 模型名会被拆成「模型大名 / 版本 / 类型 / 子号」四段（后端 aiapi/vendor.ParseModelID），

export function apiKindHint(k: string) {
  const map: Record<string, string> = {
    openai: '标准 /v1/images/generations（豆包 Seedream、gpt-image-2、多数中转）',
    mj: 'Midjourney 代理协议：/mj/submit/imagine + 任务轮询；模型标识含 niji 即走 Niji 机器人',
    gemini: 'Google generateContent（responseModalities=IMAGE），如 gemini-2.5-flash-image（Nano Banana）',
    claude: 'Anthropic Messages API：POST /v1/messages，x-api-key + anthropic-version；system 走顶层字段，响应为 content block 数组',
  };
  return map[k] || '';
}


export function fmtTok(n?: number) {
  if (!n) return '0';
  if (n >= 1000000) return (n / 1000000).toFixed(2) + 'M';
  if (n >= 1000) return (n / 1000).toFixed(1) + 'k';
  return String(n);
}

// 金额展示：整数不带小数位，避免 10.0000 这种噪声
export function fmtMoney(n?: number) {  if (n === undefined || n === null) return '—';
  return Number.isInteger(n) ? String(n) : n.toFixed(4).replace(/0+$/, '').replace(/\.$/, '');
}

// ---------- API 卡池 ----------