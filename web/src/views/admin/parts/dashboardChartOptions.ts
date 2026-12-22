function deviceName(n: string) {
  return ({ desktop: '桌面端', phone: '手机端', tablet: '平板', unknown: '未知' } as Record<string, string>)[n] || n;
}

const PIE_COLORS = ['#6366f1', '#14b8a6', '#f59e0b', '#ef4444', '#8b5cf6', '#0ea5e9', '#84cc16', '#f472b6'];
export function clientPieOption(grp: { key: string; items: any[] }) {
  const items = (grp.items || []).map((it: any) => ({
    name: grp.key === 'device' ? deviceName(it.name) : it.name,
    value: Number(it.cnt) || 0,
  }));
  return {
    tooltip: { trigger: 'item', formatter: '{b}：{c}（{d}%）' },
    legend: { bottom: 0, type: 'scroll', itemWidth: 9, itemHeight: 9, textStyle: { fontSize: 11 } },
    color: PIE_COLORS,
    series: [
      {
        type: 'pie',
        radius: ['46%', '68%'],
        center: ['50%', '44%'],
        avoidLabelOverlap: true,
        itemStyle: { borderColor: 'var(--bg-card, #fff)', borderWidth: 2 },
        label: { show: false },
        labelLine: { show: false },
        emphasis: { label: { show: true, fontSize: 13, fontWeight: 'bold', formatter: '{b}\n{d}%' } },
        data: items,
      },
    ],
  };
}

// 模型热度：主名分组 + 支链堆叠。
// 为什么不是「每个完整模型一根柱」：deepseek-v4.1-flash / -pro 会各占一列，
// 十几列之后完全看不出「主力是哪个家族」；堆叠后一眼看到家族总量，再看支链占比。
// 支链少的（1~2 个）看起来仍是普通柱，不会因为堆叠而变乱。
export function aiStackOption(list: { family: string; total: number; variants: { name: string; requests: number }[] }[]) {
  const isDark = document.documentElement.classList.contains('dark');
  const axis = isDark ? '#94a3b8' : '#64748b';
  const split = isDark ? 'rgba(148,163,184,0.18)' : 'rgba(148,163,184,0.22)';
  // 支链颜色：按出现顺序取调色板，同一支链在不同家族里颜色一致
  const palette = ['#6366f1', '#14b8a6', '#f59e0b', '#ef4444', '#8b5cf6', '#0ea5e9', '#84cc16'];
  const variantNames: string[] = [];
  list.forEach((f) => f.variants.forEach((v) => { if (!variantNames.includes(v.name)) variantNames.push(v.name); }));

  return {
    grid: { left: 8, right: 16, top: 28, bottom: 8, containLabel: true },
    tooltip: { trigger: 'axis', axisPointer: { type: 'shadow' } },
    legend: { top: 0, textStyle: { color: axis, fontSize: 10 }, itemHeight: 8, itemWidth: 10 },
    xAxis: {
      type: 'category',
      data: list.map((f) => f.family),
      axisLabel: { color: axis, fontSize: 10, interval: 0, rotate: list.length > 4 ? 20 : 0 },
      axisLine: { lineStyle: { color: split } },
      axisTick: { show: false },
    },
    yAxis: { type: 'value', axisLabel: { color: axis, fontSize: 10 }, splitLine: { lineStyle: { color: split } } },
    series: variantNames.map((vn, i) => ({
      name: vn,
      type: 'bar',
      stack: 'ai-model',
      barMaxWidth: 34,
      itemStyle: { color: palette[i % palette.length], borderRadius: i === variantNames.length - 1 ? [4, 4, 0, 0] : 0 },
      data: list.map((f) => f.variants.find((v) => v.name === vn)?.requests || 0),
    })),
  };
}

// AI 排行图：横向柱状 —— 模型名/渠道地址普遍很长，纵向柱子会把标签压成省略号。
// 倒序传入让「第一名在最上面」，符合排行榜直觉；数值直接标在柱尾，不用悬停才看到。
export function aiBarOption(list: { name: string; requests: number; tokens?: number }[]) {
  const rows = [...list].sort((a, b) => a.requests - b.requests);
  const isDark = document.documentElement.classList.contains('dark');
  const axis = isDark ? '#94a3b8' : '#64748b';
  const split = isDark ? 'rgba(148,163,184,0.18)' : 'rgba(148,163,184,0.22)';
  return {
    grid: { left: 8, right: 56, top: 8, bottom: 8, containLabel: true },
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      formatter: (ps: any[]) => {
        const p = ps[0];
        const row = rows[p.dataIndex];
        const tok = row.tokens ? `<br/>tokens ${row.tokens.toLocaleString()}` : '';
        return `${p.name}<br/>请求 ${row.requests}${tok}`;
      },
    },
    xAxis: { type: 'value', axisLabel: { color: axis, fontSize: 10 }, splitLine: { lineStyle: { color: split } } },
    yAxis: {
      type: 'category',
      data: rows.map((r) => r.name),
      axisLabel: { color: axis, fontSize: 10, width: 150, overflow: 'truncate' },
      axisLine: { lineStyle: { color: split } },
      axisTick: { show: false },
    },
    series: [{
      type: 'bar',
      data: rows.map((r) => r.requests),
      barMaxWidth: 14,
      itemStyle: {
        borderRadius: [0, 6, 6, 0],
        color: { type: 'linear', x: 0, y: 0, x2: 1, y2: 0,
          colorStops: [{ offset: 0, color: '#6366f1' }, { offset: 1, color: '#14b8a6' }] },
      },
      label: { show: true, position: 'right', color: axis, fontSize: 10 },
    }],
  };
}
