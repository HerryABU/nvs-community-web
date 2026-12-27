import {
  Setting, View, DataAnalysis, Medal, Warning, Bell, DataLine, Monitor,
  Collection, Lock, Histogram, Stamp, Key, ChatDotRound, Cpu, WarningFilled,
  Box, Notebook, TrendCharts, Connection, Postcard, Lightning, Brush, Grid, Message,
  Timer, Coin, MagicStick, ChatLineRound, ChatDotSquare, Present, Operation, CreditCard, Aim, User, Sunny,
  Menu, Odometer, Tools, Refresh,
} from '@element-plus/icons-vue';

// 管理员控制台「管理功能」分类数据（F8：分类折叠 + ?category=/?item= 深链定位）。
// 从 AdminDashboard.vue 抽出，避免仪表盘文件膨胀（无上帝类）；新增功能只需在此追加条目。

export interface AdminMenuItem {
  title: string;
  desc: string;
  path: string;
  icon: any;
  color: string;
  /** 仅超级管理员（站长）可见 */
  superOnly?: boolean;
}

export interface AdminMenuCategory {
  key: string;
  title: string;
  icon: any;
  color: string;
  items: AdminMenuItem[];
}

export const adminMenuCategories: AdminMenuCategory[] = [
  {
    key: 'site',
    title: '站点配置',
    icon: Setting,
    color: 'var(--gradient-blue)',
    items: [
      { title: '站点设置', desc: '站点名称、首页主模块、平台指南、备案、robots.txt', path: '/admin/settings', icon: Setting, color: 'var(--gradient-blue)' },
      { title: '外部依赖', desc: 'FFmpeg · 硬件隔离运行时探测 · 可执行程序自托管开关', path: '/admin/dependencies', icon: Tools, color: 'var(--gradient-amber)' },
      { title: '自动更新', desc: '检查并拉取 GitHub Release 最新版本 · SHA256 校验 · 一键替换重启', path: '/admin/update', icon: Refresh, color: 'var(--gradient-success)', superOnly: true },
      { title: '功能开关', desc: '关闭指定功能后，用户访问对应页面与接口会被拒绝', path: '/admin/feature-toggles', icon: Operation, color: 'var(--gradient-purple)', superOnly: true },
      { title: '导航模块布局', desc: '控制导航栏（前面）与「更多」中的模块；仅超级管理员', path: '/admin/nav-layout', icon: Menu, color: 'var(--gradient-indigo)', superOnly: true },
      { title: '登录方式管理', desc: '邮箱/手机号/微信扫码入口 · 注册验证 · SMTP 通道 · 域名限制', path: '/admin/login-methods', icon: Message, color: 'var(--gradient-indigo)' },
      { title: '自定义主页', desc: '编排首页区块：头图/公告/模块/博客/版块/最新帖/自定义HTML/链接', path: '/admin/home-blocks', icon: Grid, color: 'var(--gradient-teal)' },
      { title: '自定义主题', desc: 'alist 式全局主题：CSS 消毒后全站生效', path: '/admin/theme', icon: Brush, color: 'var(--gradient-pink)' },
      { title: '狂暴模式', desc: '评论区实时推送（SSE）开关与带宽参数', path: '/admin/rage', icon: Lightning, color: 'var(--gradient-purple)' },
      { title: '评论区策略', desc: '楼加密的连带范围：只锁楼正文，还是连楼内回复一起藏', path: '/admin/comment-policy', icon: ChatLineRound, color: 'var(--gradient-indigo)' },
      { title: '数据库管理', desc: 'SQLite↔MySQL 迁移 / 多库备份', path: '/admin/database', icon: DataLine, color: 'var(--gradient-teal)' },
      { title: '健康检查', desc: '服务器 / 数据库 / 网络 / 前端 API', path: '/admin/health', icon: Monitor, color: 'var(--gradient-success)' },
      { title: '远程站点互通', desc: '远程 NVS 站点互联与作品同步', path: '/admin/sites', icon: Connection, color: 'var(--gradient-teal)' },
      { title: '阅读权限', desc: '小说/博客作品级权限 · 可用等级 · 会员门槛 · 付费解锁开关', path: '/admin/read-permission', icon: Lock, color: 'var(--gradient-indigo)' },
    ],
  },
  {
    key: 'security',
    title: '合规与安全',
    icon: Lock,
    color: 'var(--gradient-danger)',
    items: [
      { title: '合规中心', desc: '等保指引 · 检查工具箱 · 自查报告', path: '/admin/compliance', icon: Medal, color: 'var(--gradient-success)' },
      { title: '漏洞管理', desc: '漏洞整改闭环留痕 · 报告导出', path: '/admin/vulnerabilities', icon: Warning, color: 'var(--gradient-danger)' },
      { title: '日志脱敏', desc: '生产环境日志敏感信息脱敏 · 176号令合规', path: '/admin/log-redact', icon: View, color: 'var(--gradient-danger)' },
      { title: '密码与国密', desc: '国际轨 / 国密轨 / 双轨 · 证书就绪与握手可观测 · 同样支持标准 TLS', path: '/admin/crypto', icon: Key, color: 'var(--gradient-teal)' },
      { title: '蜜罐与日志记录', desc: '蜜罐等级 · 记录字段勾选 · SQLi 诱饵 · JA3 采集率 · 攻击会话取证', path: '/admin/honeypot', icon: Aim, color: 'var(--gradient-danger)' },
      { title: '注册门槛与防刷', desc: '邀请码 · 设备指纹 · 账号年龄 · 新号限额 · API Key 告警', path: '/admin/gate', icon: Lock, color: 'var(--gradient-danger)' },
      { title: '充值风控', desc: '入账前打分 · 打标/拦截待复核 · 蜜罐与设备联动', path: '/admin/risk', icon: CreditCard, color: 'var(--gradient-rose)' },
      { title: 'AIGC 内容标识', desc: 'GB 45438—2025 · 显式角标 + 隐式元数据 · 豁免留痕 · ProduceID 核验', path: '/admin/aigc', icon: Stamp, color: 'var(--gradient-purple)' },
      { title: '隔离墙配置', desc: '敏感分区列表与确认流程', path: '/admin/wall', icon: Lock, color: 'var(--gradient-accent)' },
      { title: '隔离墙访问记录', desc: '谁/何时进入敏感分区 · 176号令合规', path: '/admin/wall-access', icon: Histogram, color: 'var(--gradient-blue)' },
      { title: '网络诊断与攻击流量', desc: '用户分布 · IP/UA 分类 · 防爬攻击识别', path: '/admin/net-diag', icon: Connection, color: 'var(--gradient-accent)' },
      { title: '限流与 API Key', desc: '四层身份配额 · 爬虫识别 · 访问审计', path: '/admin/ratelimit', icon: Key, color: 'var(--gradient-accent)' },
      { title: 'XSS 规则库', desc: '维护 XSS 防御正则规则（动态更新）', path: '/admin/security', icon: Key, color: 'var(--gradient-accent)' },
    ],
  },
  {
    key: 'content',
    title: '内容治理',
    icon: WarningFilled,
    color: 'var(--gradient-accent)',
    items: [
      { title: 'AI 审核', desc: 'AI 内容审核功能：开关 · 判定模型 · 送检策略 · 批次间隔 · 处置阈值 · 恶意举报者', path: '/admin/ai-moderation', icon: MagicStick, color: 'var(--gradient-purple)' },
      { title: '审核', desc: 'AI 判定后的待办复核：放行 / 删除留证 / 封禁留证（违规与存疑优先）', path: '/admin/moderation', icon: WarningFilled, color: 'var(--gradient-accent)' },
      { title: 'AI 防越狱', desc: '对话内容安全闸：规则 + 蓝队模型批次判定 + 用户观察期/冷却', path: '/admin/ai-safety', icon: Lock, color: 'var(--gradient-danger)' },
      { title: '绥靖名单', desc: '以疏代堵：绥靖模式静默入档的可疑/恶意用户，改档/清除/加注', path: '/admin/supervise', icon: View, color: 'var(--gradient-danger)' },
      { title: '心理危机干预', desc: '独立模块：高危观察期用户 · AI 干预报告 · 热线与判定提示词', path: '/admin/crisis', icon: Sunny, color: 'var(--gradient-blue)' },
      { title: '舆情守卫', desc: '评论区话题条件拦截：同一句话在亚文化下只标注、在性别/政治议题下才拦；词表每日自动更新', path: '/admin/sentiment', icon: ChatLineRound, color: 'var(--gradient-purple)' },
      { title: '举报处理', desc: '审核举报、删除违规内容', path: '/admin/reports', icon: Warning, color: 'var(--gradient-accent)' },
      { title: '申诉复核', desc: '复核用户对内容处置的异议', path: '/admin/appeals', icon: Warning, color: 'var(--gradient-amber)' },
      { title: '违禁词库', desc: '标记/删除/替换 · 关键词+正则双模式', path: '/admin/badwords', icon: Warning, color: 'var(--gradient-danger)' },
      { title: '内容封禁', desc: '小说/章节封禁 · 记录176原因 · 可解封', path: '/admin/ban', icon: Lock, color: 'var(--gradient-danger)' },
      { title: '内容留证', desc: 'softdel 回收站 · 删除/封禁可追溯', path: '/admin/softdel', icon: Box, color: 'var(--gradient-purple)' },
      { title: '内容抢救台', desc: '二级密码应急预览/软删除留证', path: '/admin/emergency', icon: WarningFilled, color: 'var(--gradient-accent)' },
      { title: 'HTML/WASM 审核', desc: '可疑内容人工判定 · 封存件处置 · 审核记录', path: '/admin/html-review', icon: Cpu, color: 'var(--gradient-purple)' },
      { title: '作者主页审核', desc: '自定义公开主页消毒预览 · 原文送站长复核 · 通过/驳回', path: '/admin/home-customize-review', icon: View, color: 'var(--gradient-pink)' },
      { title: '热词统计', desc: '评论/回帖高频词聚合 · 舆情观测', path: '/admin/hotwords', icon: Histogram, color: 'var(--gradient-blue)' },
      { title: '实名与未成年保护', desc: '核验提供商配置 · 实名策略 · 未成年模式 · 实名记录', path: '/admin/realname', icon: Postcard, color: 'var(--gradient-success)' },
    ],
  },
  {
    key: 'community',
    title: '社区运营',
    icon: ChatDotRound,
    color: 'var(--gradient-teal)',
    items: [
      { title: '用户管理', desc: '搜索/筛选用户 · 角色与状态 · 封禁解封 · 额度覆盖', path: '/admin/users', icon: User, color: 'var(--gradient-primary)' },
      { title: '论坛板块管理', desc: '板块增删、审查、排序', path: '/admin/forums', icon: ChatDotRound, color: 'var(--gradient-blue)' },
      { title: '群组管理', desc: '群列表 · 封禁/解散 · 建群额度（按角色 + 按人覆盖）', path: '/admin/groups', icon: Present, color: 'var(--gradient-teal)' },
      { title: '博客分类与回收站', desc: '博客分类管理 · 全站用户自删内容监管', path: '/admin/blog-categories', icon: Notebook, color: 'var(--gradient-teal)' },
      { title: '社区动态', desc: '最近用户、作品、评论、帖子', path: '/admin/community', icon: TrendCharts, color: 'var(--gradient-teal)' },
      { title: 'web 项目额度与审核', desc: '广场发布额度配置 + 超额发布审核队列', path: '/admin/web-quota', icon: Box, color: 'var(--gradient-purple)' },
      { title: '每日发文限额', desc: '按用户等级配置每日发布数量/字数 · 按人覆盖 · AI 计入', path: '/admin/daily-publish', icon: Timer, color: 'var(--gradient-indigo)' },
      { title: '代币与卡密', desc: '平台内消费积分开关/命名 · 卡密生成作废 · 授信调整', path: '/admin/token', icon: Coin, color: 'var(--gradient-amber)' },
      { title: 'VIP 等级卡密', desc: '发放会员等级与天数 · 解锁 VIP 可见作品 · 等级上限由阅读权限配置决定', path: '/admin/vip-cards', icon: Medal, color: 'var(--gradient-purple)' },
      { title: 'VIP 申请与财务审核', desc: 'VIP 作者申请批准/驳回 · 作者收益与提现审核 · 财务总览', path: '/admin/vip-applications', icon: Medal, color: 'var(--gradient-amber)' },
      { title: '在线支付通道', desc: '微信/支付宝聚合充值 · 档位面额 · 幂等到账 · 手动补单', path: '/admin/payment', icon: CreditCard, color: 'var(--gradient-success)' },
      { title: '公告栏', desc: '站点公告发布 · 合规通知', path: '/admin/announcements', icon: Bell, color: 'var(--gradient-blue)' },
      { title: '运营位', desc: '自定义导航菜单 · 首页轮播 · 每日签到 · 访客设置', path: '/admin/ops', icon: Grid, color: 'var(--gradient-teal)' },
      { title: '书目分类管理', desc: '平台书目分类的增删改', path: '/admin/categories', icon: Collection, color: 'var(--gradient-purple)' },
    ],
  },
  {
    key: 'selfhost',
    title: '自托管',
    icon: Connection,
    color: 'var(--gradient-teal)',
    items: [
      { title: '自托管运行时管理', desc: '语言与版本目录（Java/Go/Node…）· 编译型或解释型 · 平台不负责安装', path: '/admin/selfhost/runtimes', icon: Cpu, color: 'var(--gradient-blue)' },
      { title: '自托管项目管理', desc: '源码与可执行文件复核 · 通过/驳回/停止 · 源码豁免', path: '/admin/selfhost/projects', icon: Box, color: 'var(--gradient-purple)' },
      { title: '反向代理管理', desc: '最长前缀匹配 · 上游与超时 · 一键启停 · 强制源码开关', path: '/admin/selfhost/routes', icon: Connection, color: 'var(--gradient-success)' },
      { title: '端口直派', desc: '管理员直接把路径指派到本机端口（GWh 同款），保存即热加载', path: '/admin/selfhost/direct-routes', icon: Aim, color: 'var(--gradient-blue)' },
      { title: 'TCP 端口映射', desc: '四层转发：监听端口 → 目标主机端口', path: '/admin/selfhost/port-maps', icon: Connection, color: 'var(--gradient-purple)' },
      { title: '用量与隔离', desc: '项目上下行流量 / 占用体积 · 跨空间访问自检', path: '/admin/selfhost/usage', icon: DataAnalysis, color: 'var(--gradient-amber)' },
      { title: '资源体检', desc: '流量限额 · 数据占用 · 权限配置，逐项目检测并可超额拦截', path: '/admin/selfhost/monitor', icon: Odometer, color: 'var(--gradient-danger)' },
      { title: '路径隔离代理', desc: 'pass-through / strip / isolated 三种模式，GWh 同款', path: '/admin/selfhost/iso-services', icon: Operation, color: 'var(--gradient-indigo)' },
      { title: '安全扫描', desc: '上传恶意指令检测 · 自动关停警台告警 · 用户封禁', path: '/admin/selfhost/security', icon: Lock, color: 'var(--gradient-danger)' },
    ],
  },
  {
    key: 'algo',
    title: '算法与推荐',
    icon: DataAnalysis,
    color: 'var(--gradient-purple)',
    items: [
      { title: '算法管理', desc: '推荐排序规则 · 算法说明 · 用户选择权', path: '/admin/algorithms', icon: DataAnalysis, color: 'var(--gradient-purple)' },
    ],
  },
  {
    key: 'ai',
    title: 'AI 能力',
    icon: MagicStick,
    color: 'var(--gradient-purple)',
    items: [
      { title: 'AI 模型池', desc: 'OpenAI 兼容上游配置 · 密钥加密存储 · 按量计费（对话/绘画/视频）', path: '/admin/ai-pool', icon: MagicStick, color: 'var(--gradient-purple)' },
      { title: 'AI 智能体', desc: '对话人设预设 · 系统提示词 · 工作台卡片', path: '/admin/ai-agents', icon: ChatLineRound, color: 'var(--gradient-indigo)' },
      { title: '智能体投稿', desc: '用户提交特殊提示词 · 站长审核开关 · 通过即上架广场', path: '/admin/agent-review', icon: ChatDotSquare, color: 'var(--gradient-indigo)' },
      { title: 'AI 工作台菜单', desc: '左栏自定义应用 · 站内面板或外链 · 站长统一配置', path: '/admin/ai-menu', icon: Grid, color: 'var(--gradient-blue)' },
      { title: '模型收费', desc: '分类默认价 + 单模型覆盖价 · 用户侧价目表的数据源', path: '/admin/ai-pricing', icon: Coin, color: 'var(--gradient-amber)' },
      { title: '免费 AI 额度', desc: '每日免费调用额度（次数/tokens）· 用尽才扣代币 · 按人覆盖', path: '/admin/ai-free-quota', icon: Present, color: 'var(--gradient-teal)' },
      { title: 'AI 数据审计', desc: '会话/作品/调用流水只读查询 · 排查与对账', path: '/admin/ai-logs', icon: DataAnalysis, color: 'var(--gradient-blue)' },
      { title: 'AI 功能配置', desc: '能力开关（BYOK/混图/换脸）· 上下文条数 · 每日限额 · 厂商字典', path: '/admin/ai-features', icon: Operation, color: 'var(--gradient-teal)' },
      { title: '提示词模板', desc: '类型文学默认框架 · 变量注入 · 版本回滚 · 渲染预览', path: '/admin/ai-templates', icon: MagicStick, color: 'var(--gradient-purple)' },
      { title: 'AI 评论机器人', desc: '评论区 @ai 召唤回复 · 每日限流 · 发起人付费', path: '/admin/ai-bot', icon: ChatLineRound, color: 'var(--gradient-pink)' },
      { title: 'AI 成本与转化', desc: '全站总预算 · 高峰排队 · 三维限流 · 免费→付费漏斗 · 语音模型', path: '/admin/ai-cost', icon: Coin, color: 'var(--gradient-amber)' },
    ],
  },
  {
    key: 'police',
    title: '警方取证',
    icon: Stamp,
    color: 'var(--gradient-danger)',
    items: [
      { title: '警方取管台', desc: '取证留证 · 软删除查看 · 凭证下载', path: '/police', icon: Stamp, color: 'var(--gradient-danger)' },
      { title: '取证申请审批', desc: '警方取证包导出申请的审批流（批准 / 驳回）', path: '/admin/police-evidence', icon: Postcard, color: 'var(--gradient-danger)' },
      { title: '联动工单', desc: '建单/派单/进展/结案 · 超期与未派单口径', path: '/admin/tickets', icon: Postcard, color: 'var(--gradient-danger)' },
    ],
  },
];
