<template>
  <div class="admin-page">
    <AdminHeader title="违禁词库" subtitle="标记 / 删除 / 替换 · 关键词 + 正则双模式 · 可配置适用范围" :icon="Warning" />
    <div class="admin-page-body admin-panel">
      <el-tabs v-model="activeTab">
        <!-- ═══════════ Tab 1: 规则管理 ═══════════ -->
        <el-tab-pane label="规则管理" name="rules">
          <el-alert
            type="info"
            :closable="false"
            show-icon
            style="margin-bottom: 16px"
            title="违禁词规则库"
            description="规则在章节、评论、论坛、博客等用户内容保存前动态应用（Go RE2 正则语法），修改后立即生效。动作「标记」= 命中内容正常保存但进入下方待审列表，由管理员处理；「删除」= 删除匹配内容；「替换」= 替换为指定文本。匹配方式「关键词」= 字面匹配自动转义，填词即用；「正则」= 支持 (?i) 忽略大小写、(?m) 多行、\p{Han} Unicode 属性等全方位正则。"
          />

          <div class="admin-toolbar">
            <el-button type="primary" size="small" @click="openAdd"><el-icon><Plus /></el-icon> 新增违禁词</el-button>
            <el-button size="small" @click="openTest()"><el-icon><Search /></el-icon> 测试规则</el-button>
            <el-button size="small" @click="loadWords" :loading="loading"><el-icon><Refresh /></el-icon> 刷新</el-button>
            <el-button size="small" type="success" plain @click="doExport"><el-icon><Download /></el-icon> 导出 JSON</el-button>
            <el-button size="small" type="success" plain @click="showImport = true"><el-icon><Upload /></el-icon> 导入 JSON</el-button>
            <el-button size="small" type="primary" plain @click="openSearchAugment"><el-icon><MagicStick /></el-icon> 补充违禁词</el-button>
            <el-button size="small" type="warning" plain @click="switchToFlags"><el-icon><Warning /></el-icon> 待审列表（{{ pendingCount }}）</el-button>
            <el-button size="small" type="danger" plain @click="dedupeWords"><el-icon><Delete /></el-icon> 清理重复词</el-button>
          </div>

          <!-- 分组筛选 + 批量操作：同一分类的词就是一个组（如「赌博」），
               选中整组后一次改动作，不必逐条点开 -->
          <div class="admin-toolbar" style="flex-wrap: wrap; gap: 8px">
            <el-input v-model="wordSearch" size="small" clearable placeholder="搜索规则名 / 违禁词 / 分类 / 标签" style="width: 260px"
              @keyup.enter="wordPage = 1; loadWords()" @clear="wordPage = 1; loadWords()">
              <template #prefix><el-icon><Search /></el-icon></template>
              <template #append>
                <el-button @click="wordPage = 1; loadWords()">搜索</el-button>
              </template>
            </el-input>
            <el-select v-model="groupFilter" size="small" clearable filterable allow-create placeholder="按分组（分类）筛选" style="width: 180px">
              <el-option v-for="g in groups" :key="g.name" :label="`${g.name}（${g.count}）`" :value="g.name" />
            </el-select>
            <template v-if="selectedWords.length">
              <span class="muted small">已选 {{ selectedWords.length }} 条</span>
              <el-select v-model="batchAction" size="small" placeholder="批量改动作" style="width: 130px">
                <el-option label="标记" value="mark" />
                <el-option label="删除" value="delete" />
                <el-option label="替换" value="replace" />
              </el-select>
              <el-select v-model="batchCategory" size="small" filterable allow-create default-first-option placeholder="批量归类" style="width: 150px">
                <el-option v-for="c in presetCategories" :key="c" :label="c" :value="c" />
              </el-select>
              <el-button size="small" type="primary" plain :loading="batchLoading" @click="applyBatchUpdate">应用批量修改</el-button>
              <el-button size="small" type="danger" plain @click="applyBatchDelete">批量删除</el-button>
            </template>
          </div>

          <el-table :data="pagedWords" v-loading="loading" style="width: 100%"
            row-key="id" @selection-change="onWordSelection">
            <el-table-column type="selection" width="44" />
            <el-table-column prop="id" label="ID" width="60" />
            <el-table-column prop="name" label="规则名称" min-width="130" />
            <el-table-column label="匹配方式" width="90">
              <template #default="{ row }">
                <el-tag size="small" :type="row.match_type === 'regex' ? 'info' : 'success'">{{ row.match_type === 'regex' ? '正则' : '关键词' }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="违禁词 / 正则" min-width="200" show-overflow-tooltip>
              <template #default="{ row }">
                <code class="rule-pattern">{{ row.pattern }}</code>
              </template>
            </el-table-column>
            <el-table-column label="动作" width="90">
              <template #default="{ row }">
                <el-tag size="small" :type="actionTag(row.action)">{{ actionLabel(row.action) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="分类" width="120">
              <template #default="{ row }">
                <el-tag v-if="row.category" size="small" :type="categoryTag(row.category)" effect="plain">{{ row.category }}</el-tag>
                <span v-else class="muted">—</span>
                <div v-if="row.tags" class="row-tags">{{ row.tags }}</div>
              </template>
            </el-table-column>
            <el-table-column label="替换文本" width="110">
              <template #default="{ row }">
                <span v-if="row.action === 'replace' && row.replacement" class="rule-replace">{{ row.replacement }}</span>
                <span v-else class="muted">—</span>
              </template>
            </el-table-column>
            <el-table-column label="适用范围" width="170">
              <template #default="{ row }">
                <div v-if="row.scope === 'all' || !row.scope"><el-tag size="small" type="primary" effect="plain">全部内容</el-tag></div>
                <div v-else style="display: flex; flex-wrap: wrap; gap: 4px">
                  <el-tag v-for="s in (row.scope || '').split(',')" :key="s" size="small" effect="plain">{{ scopeLabel(s) }}</el-tag>
                </div>
              </template>
            </el-table-column>
            <el-table-column label="状态" width="80">
              <template #default="{ row }">
                <el-switch :model-value="row.enabled" @change="(v: any) => toggleEnabled(row, v)" />
              </template>
            </el-table-column>
            <el-table-column prop="description" label="说明" min-width="140" show-overflow-tooltip />
            <el-table-column label="操作" width="220" fixed="right">
              <template #default="{ row }">
                <el-button size="small" @click="openEdit(row)">编辑</el-button>
                <el-button size="small" @click="openTest(row)">测试</el-button>
                <el-button size="small" type="danger" @click="removeWord(row)">删除</el-button>
              </template>
            </el-table-column>
            <template #empty><EmptyState icon="📭" text="暂无违禁词" description="点击「新增违禁词」添加" /></template>
          </el-table>
          <!-- 规则太多时全铺一页很难找，前端本地分页（数据本来就是全量拉取） -->
          <div style="margin-top: 12px; display: flex; justify-content: flex-end">
            <el-pagination
              layout="prev, pager, next, total, sizes"
              :total="filteredWords.length"
              :page-sizes="[20, 50, 100, 200]"
              :page-size="wordPageSize"
              :current-page="wordPage"
              @current-change="wordPage = $event"
              @size-change="(s: number) => { wordPageSize = s; wordPage = 1 }"
            />
          </div>
        </el-tab-pane>

        <!-- ═══════════ Tab 2: 标记待审 ═══════════ -->
        <el-tab-pane :label="`标记待审${pendingCount > 0 ? '（' + pendingCount + '）' : ''}`" name="flags">
          <el-alert
            type="warning"
            :closable="false"
            show-icon
            style="margin-bottom: 16px"
            title="标记待审"
            description="以下内容命中了「标记」动作的违禁词规则，内容已正常发布但被标记。请逐条审核：确认违规可「确认并删除」（软删除 + 留证），误报可「放行」。"
          />

          <div class="admin-toolbar">
            <el-radio-group v-model="flagStatus" size="small" @change="loadFlags">
              <el-radio-button value="">全部</el-radio-button>
              <el-radio-button value="pending">待审</el-radio-button>
              <el-radio-button value="confirmed">已确认违规</el-radio-button>
              <el-radio-button value="dismissed">已放行</el-radio-button>
            </el-radio-group>
            <el-button size="small" @click="loadFlags" :loading="flagLoading"><el-icon><Refresh /></el-icon> 刷新</el-button>
          </div>

          <el-table :data="flags" v-loading="flagLoading" style="width: 100%">
            <el-table-column prop="id" label="ID" width="60" />
            <el-table-column label="内容类型" width="90">
              <template #default="{ row }">
                <el-tag size="small" effect="plain">{{ contentTypeLabel(row.content_type) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="内容ID" width="70">
              <template #default="{ row }">
                <span class="mono">{{ row.content_id }}</span>
              </template>
            </el-table-column>
            <el-table-column label="作者ID" width="70">
              <template #default="{ row }">
                <span class="mono">{{ row.user_id }}</span>
              </template>
            </el-table-column>
            <el-table-column label="标题 / 片段" min-width="240" show-overflow-tooltip>
              <template #default="{ row }">
                <div v-if="row.content_title" class="flag-title">{{ row.content_title }}</div>
                <div class="flag-snippet">{{ row.snippet || '—' }}</div>
              </template>
            </el-table-column>
            <el-table-column label="命中违禁词" min-width="150">
              <template #default="{ row }">
                <div style="display: flex; flex-wrap: wrap; gap: 4px">
                  <el-tag v-for="(m, i) in (row.matched_list || [])" :key="i" size="small" type="danger">{{ m }}</el-tag>
                  <span v-if="!(row.matched_list || []).length" class="muted">—</span>
                </div>
              </template>
            </el-table-column>
            <el-table-column label="状态" width="100">
              <template #default="{ row }">
                <el-tag size="small" :type="flagStatusTag(row.status)">{{ flagStatusLabel(row.status) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="时间" width="165">
              <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
            </el-table-column>
            <el-table-column label="操作" width="220" fixed="right">
              <template #default="{ row }">
                <template v-if="row.status === 'pending'">
                  <el-button size="small" type="danger" @click="handleFlag(row, 'confirmed', true)">确认并删除</el-button>
                  <el-button size="small" type="primary" plain @click="handleFlag(row, 'confirmed', false)">确认违规</el-button>
                  <el-button size="small" @click="handleFlag(row, 'dismissed')">放行</el-button>
                </template>
                <span v-else class="muted">{{ row.note || '已处理' }}</span>
              </template>
            </el-table-column>
            <template #empty><EmptyState icon="🔍" text="暂无标记记录" /></template>
          </el-table>

          <div style="margin-top: 12px; display: flex; justify-content: flex-end">
            <el-pagination
              layout="prev, pager, next, total"
              :total="flagTotal"
              :page-size="flagPageSize"
              :current-page="flagPage"
              @current-change="flagPage = $event; loadFlags()"
            />
          </div>
        </el-tab-pane>
      </el-tabs>
    </div>

    <!-- 新增/编辑规则弹窗 -->
    <el-dialog v-model="showDialog" :title="editingId ? '编辑违禁词' : '新增违禁词'" width="600px">
      <el-form :model="form" label-width="90px">
        <el-form-item label="规则名称" required>
          <el-input v-model="form.name" placeholder="如：涉赌广告词" maxlength="128" />
        </el-form-item>
        <el-form-item label="匹配方式">
          <el-radio-group v-model="form.match_type">
            <el-radio-button value="literal">关键词（字面匹配）</el-radio-button>
            <el-radio-button value="regex">正则表达式</el-radio-button>
          </el-radio-group>
          <div class="hint-text">「关键词」= 填词即用，自动转义正则元字符；「正则」= Go RE2 语法，支持 (?i)、(?m)、\p{Han} 等。</div>
        </el-form-item>
        <el-form-item :label="form.match_type === 'regex' ? '正则表达式' : '违禁词'" required>
          <el-input v-model="form.pattern" type="textarea" :rows="3" :placeholder="form.match_type === 'regex' ? '如：(?i)casino|赌博' : '如：违禁词' " />
        </el-form-item>
        <el-form-item label="动作">
          <el-radio-group v-model="form.action">
            <el-radio-button value="mark">标记（待审）</el-radio-button>
            <el-radio-button value="delete">删除</el-radio-button>
            <el-radio-button value="replace">替换</el-radio-button>
          </el-radio-group>
          <div class="hint-text">「标记」= 内容正常发布但进入待审列表，由管理员处理；「删除」= 删除匹配内容；「替换」= 替换为下方文本。</div>
        </el-form-item>
        <el-form-item v-if="form.action === 'replace'" label="替换文本" required>
          <el-input v-model="form.replacement" placeholder="替换为指定文本（如：***）" maxlength="256" />
        </el-form-item>
        <el-form-item label="适用范围">
          <el-checkbox-group v-model="form.scopeList">
            <el-checkbox value="chapter">章节</el-checkbox>
            <el-checkbox value="comment">评论</el-checkbox>
            <el-checkbox value="forum">论坛</el-checkbox>
            <el-checkbox value="blog">博客</el-checkbox>
            <el-checkbox value="feed">动态</el-checkbox>
          </el-checkbox-group>
          <div class="hint-text">不选或全选模块 = 全部内容生效。</div>
        </el-form-item>
        <el-form-item label="话题范围">
          <el-checkbox-group v-model="form.scopeList">
            <el-checkbox value="topic:二次元区">二次元区</el-checkbox>
            <el-checkbox value="topic:二次元同人区">二次元同人区</el-checkbox>
            <el-checkbox value="topic:政治文学区">键政 / 政治文学区</el-checkbox>
            <el-checkbox value="topic:饭圈">饭圈</el-checkbox>
          </el-checkbox-group>
          <div class="hint-text">只在勾选的话题语境下生效——用于「饭圈 / 键政征用正常词」这类同一词不同语境的场景。与模块范围同时勾选时，命中任一即生效。</div>
        </el-form-item>
        <el-form-item label="启用">
          <el-switch v-model="form.enabled" />
        </el-form-item>
        <el-form-item label="说明">
          <el-input v-model="form.description" type="textarea" :rows="2" placeholder="可选：规则用途说明" />
        </el-form-item>
        <el-form-item label="分类">
          <el-select v-model="form.category" size="default" filterable allow-create default-first-option placeholder="选择或输入分类" style="width: 100%">
            <el-option v-for="c in presetCategories" :key="c" :label="c" :value="c" />
          </el-select>
        </el-form-item>
        <el-form-item label="组合标签">
          <el-input v-model="form.tags" placeholder="可选：逗号分隔的二次分类标签，如 涉政,引流" maxlength="255" />
          <div class="hint-text">用于对「不同类型的违规组合」做二次归类（如「政治+暴力」→ 高危组合），导入导出 JSON 时一并携带。</div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showDialog = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submitWord">
          {{ editingId ? '保存' : '创建' }}
        </el-button>
      </template>
    </el-dialog>

    <!-- 测试规则弹窗 -->
    <el-dialog v-model="showTest" title="测试违禁词规则" width="640px">
      <el-form label-width="90px">
        <el-form-item label="匹配方式">
          <el-radio-group v-model="testForm.match_type">
            <el-radio-button value="literal">关键词</el-radio-button>
            <el-radio-button value="regex">正则</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item :label="testForm.match_type === 'regex' ? '正则表达式' : '违禁词'" required>
          <el-input v-model="testForm.pattern" type="textarea" :rows="2" placeholder="输入要测试的关键词或正则" />
        </el-form-item>
        <el-form-item label="动作">
          <el-radio-group v-model="testForm.action">
            <el-radio-button value="mark">标记</el-radio-button>
            <el-radio-button value="delete">删除</el-radio-button>
            <el-radio-button value="replace">替换</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item v-if="testForm.action === 'replace'" label="替换文本">
          <el-input v-model="testForm.replacement" placeholder="替换为指定文本" maxlength="256" />
        </el-form-item>
        <el-form-item label="测试文本" required>
          <el-input v-model="testForm.text" type="textarea" :rows="4" placeholder="粘贴要测试的内容" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showTest = false">关闭</el-button>
        <el-button type="primary" :loading="testing" @click="runTest">测试</el-button>
      </template>

      <el-divider v-if="testResult" content-position="left">测试结果</el-divider>
      <div v-if="testResult" class="test-result">
        <div class="test-line"><span class="test-label">匹配数量：</span><el-tag :type="testResult.match_count > 0 ? 'danger' : 'success'">{{ testResult.match_count }}</el-tag></div>
        <div v-if="testResult.matches && testResult.matches.length" class="test-line">
          <span class="test-label">匹配项：</span>
          <div class="test-matches">
            <el-tag v-for="(m, i) in testResult.matches" :key="i" type="danger" size="small" class="test-match">{{ m }}</el-tag>
          </div>
        </div>
        <div class="test-line">
          <span class="test-label">处理结果：</span>
          <pre class="test-output">{{ testResult.result }}</pre>
        </div>
      </div>
    </el-dialog>

    <!-- 导入 JSON 弹窗 -->
    <el-dialog v-model="showImport" title="导入违禁词 JSON" width="640px">
      <el-alert type="info" :closable="false" show-icon style="margin-bottom: 14px"
        title="导入格式"
        description="粘贴一个 JSON 数组，每项含 name / pattern / match_type 等字段（category、tags、action、scope、replacement 可选）。已存在（同名+同方式+同词）的规则自动跳过，不会重复创建。" />
      <el-upload
        action="#"
        :auto-upload="false"
        :show-file-list="false"
        :on-change="onImportFile"
        accept=".json,application/json"
        style="margin-bottom: 12px"
      >
        <el-button size="small"><el-icon><Upload /></el-icon> 选择 .json 文件</el-button>
      </el-upload>
      <el-input v-model="importText" type="textarea" :rows="10" placeholder='[{"name":"示例","pattern":"示例词","category":"广告","tags":"引流","match_type":"literal","action":"mark","scope":"all"}]' />
      <template #footer>
        <el-button @click="showImport = false">取消</el-button>
        <el-button type="primary" :loading="importing" @click="doImport">开始导入</el-button>
      </template>
    </el-dialog>

    <!-- 补充违禁词 弹窗（AI 联网检索 / 手动录入向导 双模式） -->
    <el-dialog v-model="showSearchAugment" title="补充违禁词" width="680px">
      <el-alert type="info" :closable="false" show-icon style="margin-bottom: 14px"
        title="两种补充方式"
        description="① AI 联网检索：用具备联网检索能力的上游模型检索新出现/规避写法的违禁词与变体后批量导入（需已配置可用的对话模型）；② 手动录入向导：无模型或离线时使用，批量粘贴、一律「标记」动作、按 名称+方式+词 去重，已存在的自动跳过。" />
      <el-alert v-if="noModelHint" type="warning" :closable="false" show-icon style="margin-bottom: 12px"
        title="未检测到可用的联网模型"
        description="已为你切换到「手动录入向导」。在平台配置可用的对话模型后仍可使用 AI 联网检索。" />

      <el-tabs v-model="augmentMode">
        <!-- 模式一：AI 联网检索 -->
        <el-tab-pane label="AI 联网检索" name="ai">
          <el-form label-width="90px">
            <el-form-item label="检索模型">
              <el-select v-model="searchForm.model_id" clearable placeholder="不选 = 平台默认启用的对话模型" style="width: 100%">
                <el-option v-for="m in searchModels" :key="m.id" :label="m.name" :value="m.id">
                  <span>{{ m.name }}</span>
                  <el-tag v-if="m.search_endpoint" size="small" effect="plain" style="margin-left: 6px">/search</el-tag>
                  <el-tag v-if="m.search_native" size="small" effect="plain" style="margin-left: 6px">原生联网</el-tag>
                </el-option>
              </el-select>
              <div class="hint-text">带「/search」标记的模型提供独立检索接口（平台先检索公开资料再归纳）；带「原生联网」标记的模型由自己联网。都没标记时只做提示词降级。</div>
            </el-form-item>
            <el-form-item label="检索方式">
              <el-radio-group v-model="searchForm.search_mode">
                <el-radio-button value="auto">自动</el-radio-button>
                <el-radio-button value="endpoint">/search 检索</el-radio-button>
                <el-radio-button value="native">模型原生联网</el-radio-button>
                <el-radio-button value="prompt">不联网</el-radio-button>
              </el-radio-group>
              <div class="hint-text">「自动」按可用性降级：/search 检索 → 模型原生联网 → 不联网（只用自己的知识）。</div>
            </el-form-item>
            <el-form-item label="侧重方向">
              <el-select v-model="searchForm.focus" size="default" filterable allow-create default-first-option placeholder="选择或输入侧重方向" style="width: 100%">
                <el-option v-for="f in searchFocusOptions" :key="f" :label="f" :value="f" />
              </el-select>
            </el-form-item>
            <el-form-item label="统一归类">
              <el-select v-model="searchForm.category" size="default" filterable allow-create default-first-option placeholder="选择或输入分类（留空则由 AI 推断）" style="width: 100%">
                <el-option v-for="c in presetCategories" :key="c" :label="c" :value="c" />
              </el-select>
            </el-form-item>
          </el-form>
          <div class="augment-actions">
            <el-button type="primary" :loading="searching" @click="doSearchAugment">开始检索并导入</el-button>
            <span v-if="searching" class="hint-text">检索 + 归纳需调用上游模型，通常 10~60 秒，请勿关闭页面</span>
          </div>
          <el-divider v-if="searchResult" content-position="left">检索结果</el-divider>
          <div v-if="searchResult" class="search-result">
            <el-alert :type="searchResult.created > 0 ? 'success' : 'info'" :closable="false" :title="searchResult.message" />
            <div v-if="searchResult.search_mode" class="hint-text" style="margin-top: 8px">
              实际检索方式：{{ searchModeLabel(searchResult.search_mode) }}
              <span v-if="searchResult.search_note"> · {{ searchResult.search_note }}</span>
            </div>
            <div v-if="searchResult.items && searchResult.items.length" class="search-items">
              <div v-for="(it, i) in searchResult.items" :key="i" class="search-item">
                <code class="rule-pattern">{{ it.pattern }}</code>
                <el-tag size="small" effect="plain">{{ it.category || '其他' }}</el-tag>
                <span class="muted">{{ it.name }}</span>
              </div>
            </div>
          </div>
        </el-tab-pane>

        <!-- 模式二：手动录入向导 -->
        <el-tab-pane label="手动录入向导" name="manual">
          <el-alert type="success" :closable="false" show-icon style="margin-bottom: 12px"
            title="手动批量录入"
            description="每行一个违禁词（或短语），将一律以「标记」动作导入，按 名称+方式+词 去重，已存在自动跳过。统一归类与侧重方向会作为分类/标签附加到每条规则。" />
          <el-form label-width="90px">
            <el-form-item label="违禁词清单" required>
              <el-input v-model="manualText" type="textarea" :rows="9" placeholder="每行一个违禁词，例如：&#10;博彩推广&#10;代开发票&#10;私彩平台" />
            </el-form-item>
            <el-form-item label="统一归类">
              <el-select v-model="manualCategory" size="default" filterable allow-create default-first-option placeholder="选择或输入分类（留空=其他）" style="width: 100%">
                <el-option v-for="c in presetCategories" :key="c" :label="c" :value="c" />
              </el-select>
            </el-form-item>
            <el-form-item label="侧重方向">
              <el-select v-model="manualFocus" size="default" filterable allow-create default-first-option placeholder="选择或输入侧重方向" style="width: 100%">
                <el-option v-for="f in searchFocusOptions" :key="f" :label="f" :value="f" />
              </el-select>
            </el-form-item>
            <el-form-item label="适用范围">
              <el-checkbox-group v-model="manualScopeList">
                <el-checkbox value="chapter">章节</el-checkbox>
                <el-checkbox value="comment">评论</el-checkbox>
                <el-checkbox value="forum">论坛</el-checkbox>
                <el-checkbox value="blog">博客</el-checkbox>
              </el-checkbox-group>
              <div class="hint-text">不选或全选 = 全部内容生效。</div>
            </el-form-item>
          </el-form>
          <div class="augment-actions">
            <el-button type="primary" :loading="manualImporting" @click="doManualImport">解析并导入</el-button>
          </div>
          <el-divider v-if="manualResult" content-position="left">导入结果</el-divider>
          <div v-if="manualResult" class="search-result">
            <el-alert :type="manualResult.created > 0 ? 'success' : 'info'" :closable="false" :title="manualResult.message" />
          </div>
        </el-tab-pane>
      </el-tabs>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue';
import { Plus, Search, Refresh, Warning, Download, Upload, MagicStick, Delete } from '@element-plus/icons-vue';
import AdminHeader from '@/components/admin/AdminHeader.vue';
import { adminApi } from '@/api/admin';
import { aiApi } from '@/api/ai';
import { ElMessage, ElMessageBox } from 'element-plus';
import StateBlock from '@/components/common/StateBlock.vue';

const activeTab = ref('rules');

// 预设分类（可自定义扩展：前端 allow-create 允许输入新分类）
const presetCategories = ['政治', '色情', '暴力', '赌博', '诈骗', '广告', '违禁品', '辱骂', '其他'];

// ═══════════ 规则管理 ═══════════
const words = ref<any[]>([]);
const loading = ref(false);
const showDialog = ref(false);
const editingId = ref<number | null>(null);
const submitting = ref(false);
const form = reactive({ name: '', category: '', tags: '', match_type: 'literal', pattern: '', action: 'mark', replacement: '', scopeList: [] as string[], enabled: true, description: '' });

// ═══════════ 导入 ═══════════
const showImport = ref(false);
const importing = ref(false);
const importText = ref('');

// ═══════════ 补充违禁词（AI 联网检索 / 手动录入向导 双模式） ═══════════
const showSearchAugment = ref(false);
const augmentMode = ref<'ai' | 'manual'>('ai');
const noModelHint = ref(false);
const searching = ref(false);
const searchResult = ref<any>(null);
const searchFocusOptions = ['全部', '政治', '色情', '暴力', '毒品', '诈骗', '赌博', '广告', '辱骂', '违禁品'];
const searchForm = reactive({ focus: '全部', category: '', model_id: undefined as number | undefined, search_mode: 'auto' });
// 候选检索模型（只列启用中的对话模型）
const searchModels = ref<any[]>([]);

// 手动录入向导状态
const manualText = ref('');
const manualCategory = ref('');
const manualFocus = ref('全部');
const manualScopeList = ref<string[]>([]);
const manualImporting = ref(false);
const manualResult = ref<any>(null);

// ═══════════ 标记待审 ═══════════
const flags = ref<any[]>([]);
const flagLoading = ref(false);
const flagStatus = ref('pending');
const flagPage = ref(1);
const flagPageSize = 20;
const flagTotal = ref(0);
const pendingCount = ref(0);

// ═══════════ 测试 ═══════════
const showTest = ref(false);
const testing = ref(false);
const testForm = reactive({ match_type: 'literal', pattern: '', action: 'mark', replacement: '', text: '' });
const testResult = ref<any>(null);

// ── 分组 / 分页 / 批量操作 ──
const groups = ref<{ name: string; count: number }[]>([]);
const wordSearch = ref('');
const groupFilter = ref('');
const wordPage = ref(1);
const wordPageSize = ref(20);
const selectedWords = ref<any[]>([]);
const batchAction = ref('');
const batchCategory = ref('');
const batchLoading = ref(false);

const filteredWords = computed(() => {
  const g = groupFilter.value.trim();
  return g ? words.value.filter((w: any) => (w.category || '未分类') === g) : words.value;
});
const pagedWords = computed(() => {
  const start = (wordPage.value - 1) * wordPageSize.value;
  return filteredWords.value.slice(start, start + wordPageSize.value);
});

function onWordSelection(rows: any[]) {
  selectedWords.value = rows || [];
}

async function loadGroups() {
  try {
    const res = await adminApi.getBadWordGroups();
    groups.value = res.data.data?.groups || [];
  } catch { /* ignore */ }
}

async function applyBatchUpdate() {
  const ids = selectedWords.value.map((w: any) => w.id).filter(Boolean);
  if (!ids.length) { ElMessage.warning('请先勾选要修改的违禁词'); return; }
  if (!batchAction.value && !batchCategory.value) { ElMessage.warning('请选择动作或分类'); return; }
  batchLoading.value = true;
  try {
    const payload: any = { ids };
    if (batchAction.value) payload.action = batchAction.value;
    if (batchCategory.value) payload.category = batchCategory.value;
    const res = await adminApi.batchUpdateBadWords(payload);
    ElMessage.success(`已修改 ${res.data.data?.updated ?? ids.length} 条`);
    batchAction.value = '';
    batchCategory.value = '';
    selectedWords.value = [];
    await Promise.all([loadWords(), loadGroups()]);
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '批量修改失败');
  } finally {
    batchLoading.value = false;
  }
}

async function applyBatchDelete() {
  const ids = selectedWords.value.map((w: any) => w.id).filter(Boolean);
  if (!ids.length) { ElMessage.warning('请先勾选要删除的违禁词'); return; }
  try {
    await ElMessageBox.confirm(`将删除选中的 ${ids.length} 条违禁词规则，此操作不可恢复。`, '确认批量删除', {
      type: 'warning', confirmButtonText: '确认删除', cancelButtonText: '取消',
    });
  } catch { return; }
  try {
    const res = await adminApi.batchDeleteBadWords(ids);
    ElMessage.success(`已删除 ${res.data.data?.deleted ?? ids.length} 条`);
    selectedWords.value = [];
    await Promise.all([loadWords(), loadGroups()]);
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '批量删除失败');
  }
}

async function dedupeWords() {
  try {
    await ElMessageBox.confirm(
      '将按「匹配方式 + 违禁词」清理重复规则，同一组只保留最早创建的一条。规则名不同但词相同的会被合并。',
      '清理重复词',
      { type: 'warning', confirmButtonText: '确认清理', cancelButtonText: '取消' },
    );
  } catch { return; }
  try {
    const res = await adminApi.dedupeBadWords();
    ElMessage.success(res.data.data?.message || '已清理重复词');
    await Promise.all([loadWords(), loadGroups()]);
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '清理失败');
  }
}

async function loadWords() {
  loading.value = true;
  try {
    const res = await adminApi.getBadWords(wordSearch.value.trim());
    words.value = res.data.data || [];
    // 筛选/删除后当前页可能越界，拉回最后一页
    if ((wordPage.value - 1) * wordPageSize.value >= words.value.length) wordPage.value = 1;
  } catch { /* ignore */ }
  loading.value = false;
}

async function loadFlags() {
  flagLoading.value = true;
  try {
    const res = await adminApi.getBadWordFlags({ status: flagStatus.value, page: flagPage.value, page_size: flagPageSize });
    const d = res.data.data || {};
    flags.value = d.items || [];
    flagTotal.value = d.total || 0;
    pendingCount.value = d.pending_count ?? 0;
  } catch { /* ignore */ }
  flagLoading.value = false;
}

async function loadPendingCount() {
  try {
    const res = await adminApi.getBadWordFlags({ status: 'pending', page: 1, page_size: 1 });
    pendingCount.value = (res.data.data || {}).total || 0;
  } catch { /* ignore */ }
}

function switchToFlags() {
  activeTab.value = 'flags';
  flagStatus.value = 'pending';
  loadFlags();
}

const ALL_MODULE_SCOPES = ['chapter', 'comment', 'forum', 'blog', 'feed'];
function scopeToForm(row: any) {
  if (!row.scope || row.scope === 'all') return [...ALL_MODULE_SCOPES];
  return (row.scope || '').split(',').filter(Boolean);
}
function formToScope(list: string[]) {
  const topics = list.filter((s) => s.startsWith('topic:'));
  const modules = list.filter((s) => !s.startsWith('topic:'));
  // 只有模块全选且没勾话题才算 all；带话题时必须显式保存
  if (topics.length === 0 && (modules.length === 0 || modules.length === ALL_MODULE_SCOPES.length)) return 'all';
  return list.join(',');
}

function openAdd() {
  editingId.value = null;
  form.name = '';
  form.category = '';
  form.tags = '';
  form.match_type = 'literal';
  form.pattern = '';
  form.action = 'mark';
  form.replacement = '';
  form.scopeList = [];
  form.enabled = true;
  form.description = '';
  showDialog.value = true;
}

function openEdit(row: any) {
  editingId.value = row.id;
  form.name = row.name || '';
  form.category = row.category || '';
  form.tags = row.tags || '';
  form.match_type = row.match_type || 'literal';
  form.pattern = row.pattern || '';
  form.action = row.action || 'mark';
  form.replacement = row.replacement || '';
  form.scopeList = scopeToForm(row);
  form.enabled = !!row.enabled;
  form.description = row.description || '';
  showDialog.value = true;
}

async function submitWord() {
  if (!form.name.trim()) { ElMessage.warning('请填写规则名称'); return; }
  if (!form.pattern.trim()) { ElMessage.warning('请填写违禁词或正则表达式'); return; }
  if (form.action === 'replace' && !form.replacement.trim()) { ElMessage.warning('替换动作必须填写替换文本'); return; }
  submitting.value = true;
  const payload = {
    name: form.name,
    category: form.category || '其他',
    tags: form.tags,
    match_type: form.match_type,
    pattern: form.pattern,
    action: form.action,
    replacement: form.replacement,
    scope: formToScope(form.scopeList),
    enabled: form.enabled,
    description: form.description,
  };
  try {
    if (editingId.value) {
      await adminApi.updateBadWord(editingId.value, payload);
      ElMessage.success('规则已更新');
    } else {
      await adminApi.createBadWord(payload);
      ElMessage.success('规则已创建，已即时生效');
    }
    showDialog.value = false;
    await loadWords();
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '操作失败');
  }
  submitting.value = false;
}

async function toggleEnabled(row: any, v: boolean) {
  try {
    await adminApi.updateBadWord(row.id, { enabled: v });
    row.enabled = v;
    ElMessage.success(v ? '已启用' : '已禁用');
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '操作失败');
    await loadWords();
  }
}

async function removeWord(row: any) {
  try {
    await ElMessageBox.confirm(`确定要删除违禁词「${row.name}」吗？`, '确认删除', { type: 'warning' });
    await adminApi.deleteBadWord(row.id);
    ElMessage.success('已删除');
    await Promise.all([loadWords(), loadGroups()]);
  } catch { /* cancelled */ }
}

function openTest(row?: any) {
  testForm.match_type = row?.match_type || 'literal';
  testForm.pattern = row?.pattern || '';
  testForm.action = row?.action || 'mark';
  testForm.replacement = row?.replacement || '';
  testForm.text = '';
  testResult.value = null;
  showTest.value = true;
}

async function runTest() {
  if (!testForm.pattern.trim()) { ElMessage.warning('请输入违禁词或正则表达式'); return; }
  if (!testForm.text) { ElMessage.warning('请输入测试文本'); return; }
  testing.value = true;
  try {
    const res = await adminApi.testBadWord({ ...testForm });
    testResult.value = res.data.data;
  } catch (e: any) {
    testResult.value = null;
    ElMessage.error(e?.response?.data?.message || '测试失败');
  }
  testing.value = false;
}

async function handleFlag(row: any, status: string, deleteContent = false) {
  const label = status === 'confirmed' ? (deleteContent ? '确认违规并删除该内容？删除将软删除并留证，可追溯。' : '确认该内容违规？') : '确认该内容为误报并放行？';
  try {
    await ElMessageBox.confirm(label, status === 'dismissed' ? '放行' : '确认违规', { type: 'warning' });
    await adminApi.handleBadWordFlag(row.id, { status, delete_content: deleteContent });
    ElMessage.success(deleteContent ? '已确认违规并删除内容' : '已处理');
    await loadFlags();
    await loadPendingCount();
  } catch { /* cancelled */ }
}

// ═══════════ 展示辅助 ═══════════
function searchModeLabel(m?: string) {
  const map: Record<string, string> = {
    endpoint: '/search 检索（先检索公开资料再归纳）',
    native: '模型原生联网（请求带联网检索参数）',
    prompt: '不联网（只用模型自身知识）',
    auto: '自动',
  };
  return map[m || ''] || m || '自动';
}
function actionTag(a?: string) {
  const map: Record<string, string> = { mark: 'warning', replace: 'warning', delete: 'danger' };
  return (map[a || 'mark'] as any) || 'info';
}
function actionLabel(a?: string) {
  const map: Record<string, string> = { mark: '标记', replace: '替换', delete: '删除' };
  return map[a || 'mark'] || a || '标记';
}
function scopeLabel(s: string) {
  const map: Record<string, string> = {
    chapter: '章节', comment: '评论', forum: '论坛', blog: '博客', feed: '动态',
    'topic:二次元区': '二次元', 'topic:二次元同人区': '二次元同人',
    'topic:政治文学区': '键政', 'topic:饭圈': '饭圈',
  };
  return map[s] || s;
}
function contentTypeLabel(t: string) {
  const map: Record<string, string> = { comment: '评论', chapter: '章节', thread: '帖子', post: '回复', blog: '博客' };
  return map[t] || t;
}
function flagStatusTag(s: string) {
  const map: Record<string, string> = { pending: 'warning', confirmed: 'danger', dismissed: 'success' };
  return (map[s] as any) || 'info';
}
function flagStatusLabel(s: string) {
  const map: Record<string, string> = { pending: '待审', confirmed: '已确认违规', dismissed: '已放行' };
  return map[s] || s;
}
function formatTime(t?: string) {
  if (!t) return '—';
  return t.replace('T', ' ').slice(0, 16);
}

// 分类配色：高危类用 danger/warning，运营类用 info
function categoryTag(c?: string): string {
  const danger = ['政治', '暴恐', '违禁品', '诈骗', '赌博'];
  const warn = ['色情', '暴力'];
  if (danger.includes(c || '')) return 'danger';
  if (warn.includes(c || '')) return 'warning';
  return 'info';
}

// ═══════════ 导出 / 导入 JSON ═══════════
async function doExport() {
  try {
    const res = await adminApi.exportBadWords();
    const data = res.data?.data || [];
    const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `bad-words-${new Date().toISOString().slice(0, 10)}.json`;
    a.click();
    URL.revokeObjectURL(url);
    ElMessage.success(`已导出 ${data.length} 条规则`);
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '导出失败');
  }
}

function onImportFile(_file: any, _list: any) {
  const raw = _file?.raw as File;
  if (!raw) return;
  const reader = new FileReader();
  reader.onload = () => {
    importText.value = String(reader.result || '');
  };
  reader.readAsText(raw);
}

async function doImport() {
  let arr: any[];
  try {
    arr = JSON.parse(importText.value);
    if (!Array.isArray(arr)) throw new Error('必须为数组');
  } catch (e: any) {
    ElMessage.error('JSON 解析失败：' + (e?.message || '格式错误'));
    return;
  }
  if (!arr.length) { ElMessage.warning('没有可导入的数据'); return; }
  importing.value = true;
  try {
    const res = await adminApi.importBadWords(arr);
    const d = res.data?.data || {};
    ElMessage.success(d.message || `导入完成：新建 ${d.created || 0}，跳过 ${d.skipped || 0}`);
    showImport.value = false;
    importText.value = '';
    await loadWords();
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '导入失败');
  }
  importing.value = false;
}

// ═══════════ 补充违禁词（AI 联网检索 / 手动录入向导） ═══════════
async function loadSearchModels() {
  try {
    const res = await aiApi.listModels();
    const list = res.data?.data?.list || [];
    searchModels.value = list.filter((m: any) => m.enabled && (m.kind || 'chat') === 'chat');
  } catch { /* ignore */ }
}

function openSearchAugment() {
  augmentMode.value = 'ai';
  noModelHint.value = false;
  searchForm.focus = '全部';
  searchForm.category = '';
  searchForm.model_id = undefined;
  searchForm.search_mode = 'auto';
  searchResult.value = null;
  manualText.value = '';
  manualCategory.value = '';
  manualFocus.value = '全部';
  manualScopeList.value = [];
  manualResult.value = null;
  showSearchAugment.value = true;
  loadSearchModels();
}

async function doSearchAugment() {
  searching.value = true;
  searchResult.value = null;
  try {
    const res = await adminApi.searchAugmentBadWords({
      focus: searchForm.focus,
      category: searchForm.category || undefined,
      model_id: searchForm.model_id,
      search_mode: searchForm.search_mode,
    });
    const d = res.data?.data || {};
    searchResult.value = d;
    if (d.created > 0) {
      ElMessage.success(d.message || `新建 ${d.created} 条`);
      await loadWords();
      await loadPendingCount();
    } else {
      ElMessage.info(d.message || '未新增违禁词');
    }
  } catch (e: any) {
    const msg = e?.response?.data?.message || '';
    // 未配置可用对话模型：自动切换到手动录入向导，给出降级路径
    if (msg.includes('未配置可用的对话模型') || msg.includes('联网检索')) {
      noModelHint.value = true;
      augmentMode.value = 'manual';
      ElMessage.warning('当前未配置可用的联网模型，已切换到手动录入向导');
    } else {
      ElMessage.error(msg || '检索失败');
    }
  }
  searching.value = false;
}

// 手动录入向导：批量解析为字面关键词规则，强制 mark 动作，复用导入接口（按 名称+方式+词 去重）
function manualScopeToScope(list: string[]): string {
  if (!list.length || list.length === 4) return 'all';
  return list.join(',');
}

async function doManualImport() {
  const lines = (manualText.value || '')
    .split('\n')
    .map((s) => s.trim())
    .filter(Boolean);
  if (!lines.length) {
    ElMessage.warning('请至少填写一个违禁词（每行一个）');
    return;
  }
  const tags = manualFocus.value && manualFocus.value !== '全部' ? manualFocus.value : '';
  const items = lines.map((w) => ({
    name: w,
    pattern: w,
    match_type: 'literal',
    action: 'mark',
    category: manualCategory.value || '其他',
    tags,
    scope: manualScopeToScope(manualScopeList.value),
    enabled: true,
  }));
  manualImporting.value = true;
  try {
    const res = await adminApi.importBadWords(items);
    const d = res.data?.data || {};
    manualResult.value = d;
    if (d.created > 0) {
      ElMessage.success(d.message || `新建 ${d.created} 条`);
      await loadWords();
      await loadPendingCount();
    } else {
      ElMessage.info(d.message || '未新增违禁词');
    }
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.message || '导入失败');
  }
  manualImporting.value = false;
}

onMounted(() => {
  loadWords();
  loadGroups();
  loadPendingCount();
});
</script>

<style scoped>
.admin-page { --admin-content-max: 1200px; min-height: 100vh; padding: 24px; background: var(--bg-page, #f5f7fa); }
.admin-page-header { display: flex; align-items: center; gap: 16px; margin-bottom: 20px; }
.admin-page-header h2 { margin: 0; font-size: 1.3rem; color: var(--text-color, #333); }
.admin-page-body { max-width: 1200px; }
.hint-text { font-size: 0.8rem; color: var(--text-light, #999); line-height: 1.6; }
.muted { color: var(--text-light, #999); }
.row-tags { font-size: 0.72rem; color: var(--text-light, #999); margin-top: 2px; line-height: 1.3; }
.mono { font-family: 'Consolas', 'Monaco', monospace; }
.rule-pattern { font-family: 'Consolas', 'Monaco', monospace; font-size: 0.85rem; color: var(--el-color-danger); background: var(--el-color-danger-light-9); padding: 2px 6px; border-radius: 3px; }
.rule-replace { color: var(--el-color-primary); font-family: 'Consolas', 'Monaco', monospace; font-size: 0.85rem; }
.flag-title { font-weight: 600; color: var(--text-color, #333); margin-bottom: 2px; }
.flag-snippet { font-size: 0.82rem; color: var(--text-light, #666); line-height: 1.5; max-height: 48px; overflow: hidden; }
.test-result { padding: 0 12px; }
.test-line { display: flex; align-items: flex-start; gap: 8px; margin-bottom: 10px; }
.test-label { font-weight: 600; color: var(--text-color, #333); flex-shrink: 0; }
.test-matches { display: flex; flex-wrap: wrap; gap: 6px; }
.test-output { flex: 1; margin: 0; padding: 10px 12px; background: var(--bg-soft); border: 1px solid var(--border-color); border-radius: 6px; font-size: 0.85rem; white-space: pre-wrap; word-break: break-all; font-family: 'Consolas', 'Monaco', monospace; }
.search-result { padding: 0 12px; }
.augment-actions { display: flex; justify-content: flex-end; align-items: center; gap: 12px; margin-top: 4px; }
.search-items { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 12px; }
.search-item { display: flex; align-items: center; gap: 6px; background: var(--bg-soft); border: 1px solid var(--border-color); border-radius: 6px; padding: 4px 8px; font-size: 0.82rem; }
[data-theme="dark"] .admin-page { background: #0f172a; }
[data-theme="dark"] .admin-page-header h2 { color: #e2e8f0; }
[data-theme="dark"] .test-label { color: #e2e8f0; }
[data-theme="dark"] .flag-title { color: #e2e8f0; }
[data-theme="dark"] .test-output { background: #1e293b; border-color: #334155; color: #cbd5e1; }
[data-theme="dark"] .rule-pattern { background: #2d1b22; color: #f472b6; }
</style>
