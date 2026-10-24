# 前端开发规范

本文档定义前端项目的开发规范与最佳实践，供开发与 AI 助手共同遵循。具体依赖与脚本以 `package.json` 为准。

---

## 一、项目概览

### 技术栈

| 类别       | 技术                                                              |
| ---------- | ----------------------------------------------------------------- |
| 包管理     | Bun                                                               |
| 框架       | React 19、TypeScript                                              |
| 数据与请求 | @tanstack/react-query、axios、Zustand                             |
| 路由       | @tanstack/react-router                                            |
| 表格与列表 | @tanstack/react-table、@tanstack/react-virtual                    |
| 国际化     | i18next、react-i18next、i18next-browser-languagedetector          |
| 日期       | Day.js                                                            |
| UI 与样式  | Base UI、Hugeicons、Tailwind CSS、clsx / class-variance-authority |
| 表单       | React Hook Form、Zod                                              |
| 图表       | @visactor/vchart、@visactor/react-vchart                          |
| 工具       | qrcode.react、oxfmt、oxlint、vitest（可选）                       |

优先复用项目已有组件与能力（见 [3.3 组件](#33-组件)）；项目内无合适实现时，再评估已安装依赖及成熟、维护良好的开源库。仅在复用、组合或合理扩展仍无法满足需求时自行实现，并说明具体能力缺口。

---

## 二、目录

- [一、项目概览](#一项目概览)
- [二、目录](#二目录)
- [三、开发规范](#三开发规范)
  - [3.1 国际化](#31-国际化)
  - [3.2 代码风格与类型](#32-代码风格与类型)
  - [3.3 组件](#33-组件)
  - [3.4 性能](#34-性能)
  - [3.5 状态管理](#35-状态管理)
  - [3.6 API 请求](#36-api-请求)
  - [3.7 表单](#37-表单)
  - [3.8 路由](#38-路由)
  - [3.9 错误处理](#39-错误处理)
  - [3.10 样式](#310-样式)
  - [3.11 文件组织](#311-文件组织)
  - [3.12 可访问性](#312-可访问性)
  - [3.13 安全](#313-安全)
  - [3.14 测试](#314-测试)
  - [3.15 依赖管理](#315-依赖管理)
  - [3.16 构建与部署](#316-构建与部署)
- [四、协作与提交](#四协作与提交)
- [更新日志](#更新日志)

---

## 三、开发规范

### 3.1 国际化

- **页面文本**：所有面向用户的文案均需支持 i18n，使用 `useTranslation()` 的 `t()` 进行翻译。
- **使用场景**
  - **React 组件**：必须使用 `const { t } = useTranslation()`，以保证语言切换时组件会重新渲染。
  - **非 React 环境**（工具函数、常量、类方法）：可使用 `import { t } from 'i18next'`；此类用法不会随语言切换自动更新，仅在不依赖响应式更新的场景使用。
  - 即使父组件已使用 `useTranslation()`，子组件仍应自行使用，以保证独立性。
- **专有名词**：品牌、产品、技术术语等可保留英文（如 API、React、TypeScript）；若有约定俗成的译法则使用翻译。
- **翻译键**：使用有层级、语义清晰的键名，如 `dashboard.overview.title`，并保持命名一致。

- **枚举与文案（常量中的 i18n）**
  各 feature 的 `constants.ts` 中常出现「枚举/状态 + 展示文案」或「成功/错误消息」，须统一约定以免遗漏 i18n、用法混乱：
  - **成功/错误/提示类消息**（如 `SUCCESS_MESSAGES`、`ERROR_MESSAGES`）：常量值仅表示 **i18n 键**（与英文 fallback 同字面量）。展示时**必须**通过 `t()` 使用，例如 `toast.success(t(SUCCESS_MESSAGES.API_KEY_CREATED))`、`toast.error(t(ERROR_MESSAGES.UNEXPECTED))`，**禁止**直接 `toast.success(SUCCESS_MESSAGES.xxx)` 当作最终文案。
  - **状态/选项的 label**：在常量中统一用 **labelKey**（字符串，即 i18n 键），组件中通过 `t(config.labelKey)` 渲染；或约定用 `label` 存与 en 一致的 key 字符串，组件用 `t(config.label)`。同一 feature 内只采用一种方式，避免混用。
  - **新增此类常量时**：同步在 `src/i18n/static-keys.ts` 中登记对应 key（若项目用其做提取），或确保文案以 `t('...')` 字面量形式出现以便扫描，避免遗漏翻译。

**设置项文案（强制）**

- **写"改什么"，不写"看起来怎样"**：设置项的 key 与说明必须说清它改变的行为 —— 受影响的接口、计算口径或字段。不得用"显示 X 统计""在界面中显示 Y"这类界面呈现描述去承载行为开关。落笔前先核后端消费点：`grep -rn "common.<OptionKey>" controller service relay middleware`；消费点落在 `controller` / `service` / `relay` / `middleware` 的是行为开关，文案就写行为，只有纯前端展示位的开关才写呈现。判据：单看 key（不看说明）能说出它改了哪一块；说不出就重写。
- **用户可见文案三处要同步**：前端文案用 `t()` 包住并补齐 7 个语言包（`toast.*` 里不许出现裸英文字面量，`bun run check:i18n-copy` 会拦）；后端响应 `message` 新增文案要补进 `common/web_message_zh.go`（改完跑 `生成web消息中文表.py`，缺口必须为 0），否则界面按英文原文显示。
- **旧中文整句要整句搬，不按新英文 key 重译**：历史版本曾以中文整句作 i18n key（可用 `git log -S"<原句>"` 查到），迁移或合并时该句即最终文案，中文值整句沿用，只允许修正术语与链接。按笼统英文 key 重译会把"接口返回什么口径"翻成"界面上显示什么"，语义正是在这一步丢的。

**数字格式化与 Intl 语言参数（强制）**

- 普通数字、紧凑数字展示必须优先复用 `@/lib/format` 的 `formatNumber` / `formatCompactNumber`；金额、余额与额度使用已有 `@/lib/currency` 或对应业务封装，保留精度、单位与换算语义。已有封装无法表达的格式选项才可直接使用 `Intl.NumberFormat`，不能为统一调用方式改变数值显示精度。
- `zhCN` / `zhTW` 是项目的界面语言码，不是合法的 BCP 47 标签。来自界面语言的参数，无论直接引用、解构、变量别名或函数透传，在进入 `Intl.*`、`toLocaleString` / `toLocaleDateString` / `toLocaleTimeString` 或公共格式化函数前，必须使用 `@/i18n/languages` 的 `toIntlLocale()` 转换。禁止自行编写 `zhCN` 等语言码映射；只处理简体中文会遗漏繁体中文。
- React 组件通过 `useTranslation()` 订阅语言，在渲染时计算 `const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)`，例如 `formatNumber(value, locale)`。不得把当前语言固定在模块常量或初始 state 中；语言切换后格式必须更新。明确使用运行环境默认语言或固定协议语言的场景，可省略 locale、传 `undefined` 或使用合法的固定标签。
- `bun run lint` / `bun run lint:fix` 启用 **`project/intl-locale` error**，检查上述调用中的原始 `language` / `resolvedLanguage`、本地变量赋值与解构别名，以及非法固定标签；不得通过 lint-disable 绕过。静态检查不追踪跨函数或跨模块的数据流，调用方仍须遵守转换约定。
- 修改语言转换或数字格式化时，回归测试必须覆盖 `zhCN`、`zhTW`、其余五种界面语言，以及非法语言的降级；涉及组件语言响应时还须覆盖切换语言。修改 lint 规则须验证违规代码报错且合法转换不误报，类型检查和构建通过不能替代这些验证。

### 3.2 代码风格与类型

- **表达式**：禁止 2 层及以上嵌套三元表达式；改用 `if-else`、提前返回或抽取函数。单层三元可保留，但需简洁。
- **可读性**：控制函数圈复杂度，复杂逻辑拆成小函数；变量与函数命名需有意义，遵循驼峰等常规约定。
- **TypeScript**：避免 `any`，优先具体类型或 `unknown`；为参数与返回值显式标注类型；仅类型用途的导入使用 `import type { X } from '...'`。
- **类型检查**：每次改动 TypeScript 或 TSX 代码后都要执行类型检查（如 `bun run typecheck`）；若出现类型错误，须修复至无错误为止，不得遗留。
- **Lint 检查**：每次完成代码改动前，必须对所涉及文件执行 lint 检查，并修复这些文件中的所有 lint error；不得遗留 error。warning 可按变更范围与风险评估处理。
- **解构**：对象非必要不要进行解构，特别是组件的 props；直接使用 `props.xxx` 更清晰，避免不必要的解构增加代码复杂度。

### 3.3 组件

**先检索，再复用，最后才新增（强制）**

- **开发前检索**：新增或修改 UI 前，必须读取项目 `shadcn-ui` 技能，使用 `rg --files` / `rg` 检索 `src/components/` 和相关 `src/features/`；涉及通用交互时同时检查 `src/hooks/`。按用途和行为查找，不能只查准备新增的组件名。阅读候选组件的实现、props 和实际调用示例后再确定方案。
- **复用顺序**：优先使用满足场景的项目业务封装；能力不足时，先评估现有 props、插槽、组合方式或兼容扩展。业务封装确实不适用时，再用 `src/components/ui/` 中已有基础组件组合。项目内仍有能力缺口时，才评估引入组件或新增实现；查外部 registry 不能替代项目内检索。
- **复用到行为层**：仅使用 `Button`、`Dialog`、`AlertDialog` 等基础组件，不代表已经复用了对应的复制、确认、弹窗布局等通用能力。已有业务封装能覆盖时，必须使用该封装，禁止在 feature 内重新拼装同一套交互、状态和样式。
- **新增条件**：新增替代实现前，必须明确候选组件缺少的具体能力，并在变更说明或 PR 中记录候选路径及不能复用、组合或兼容扩展的原因。文案、图标、尺寸、颜色或所在页面不同，不构成重复实现的理由；优先通过已有 API 和主题约定处理这些差异。
- **合理组合**：允许新增承载业务数据、权限、事件和内容的 feature 组件，但其中的通用 UI 与交互必须继续复用。扩展公共组件需保持已有调用行为，不能为单个页面塞入无关业务逻辑，也不能为消除少量相似代码建立过度通用的抽象。
- **基础元素边界**：业务代码中，已有基础组件覆盖的按钮、输入框、选择器、弹层等控件，必须使用项目组件，不能手写同等控件或直接绕过封装调用底层库。普通语义化布局、隐藏字段及现有组件无法表达的特殊控件可使用原生元素；特殊控件仍须说明能力缺口并满足可访问性要求。

以下为常用检索入口，不能把本表当作完整组件清单：

| 场景                             | 优先检查的项目入口                                                                   |
| -------------------------------- | ------------------------------------------------------------------------------------ |
| 通用弹窗布局                     | `@/components/dialog`                                                                |
| 删除、危险操作及普通确认         | `@/components/confirm-dialog`                                                        |
| 复制按钮与剪贴板交互             | `@/components/copy-button`、`@/hooks/use-copy-to-clipboard`                          |
| 空状态、加载状态、错误状态       | `@/components/empty-state`、`@/components/loading-state`、`@/components/error-state` |
| 表格、分页、工具栏及列表布局     | `@/components/data-table`，先读该目录的 `README.md` 和公开导出                       |
| 按钮、输入、选择、提示等基础控件 | `@/components/ui/`，以 `components.json` 和本地实现为准                              |

- 使用函数式组件与 Hooks，单一职责；组件 props 须有明确类型（接口或类型别名）。
- **Props 使用**：组件 props 非必要不要解构，直接使用 `props.xxx` 访问属性，保持代码清晰（详见 [3.2 代码风格与类型](#32-代码风格与类型)）。
- 单文件超过约 200 行时考虑拆分子组件或将逻辑抽到自定义 Hooks；类型定义可与组件同文件或放在同模块的 `types` 中。

### 3.4 性能

- **React**：合理使用 `useMemo`、`useCallback` 减少无效重渲染；避免在渲染路径中创建新对象/数组；必要时使用 `React.memo`。
- **代码分割**：使用 `React.lazy` 与动态 `import` 做按需加载，控制首屏与路由体积。
- **资源**：图片选用合适格式与尺寸，大列表考虑虚拟滚动（如 @tanstack/react-virtual），大量图片考虑懒加载。

### 3.5 状态管理

- 使用 Zustand 的 `create` 定义 store，并为 state 与 actions 定义清晰类型。
- 组件内优先用选择器订阅，避免整 store 订阅导致多余渲染，例如：`const user = useAuthStore((s) => s.auth.user)`。
- 需持久化的状态在 store 内读写 localStorage，并在初始化时恢复。
- Store 按功能放在 `src/stores/`，单文件职责清晰，命名表意明确。

### 3.6 API 请求

- **React Query**：数据获取用 `useQuery`，变更用 `useMutation`；为每个查询配置唯一 `queryKey`（建议数组形式、层级一致）；在 `onSuccess` 中对相关 query 做 `invalidateQueries`，可配合乐观更新。服务端错误统一通过 `handleServerError` 处理（详见 [3.9 错误处理](#39-错误处理)）。
- **Axios**：使用项目统一的 `api` 实例（含 `baseURL`、`headers`、`withCredentials: true`）；GET 默认请求去重，特殊请求可通过配置关闭；认证刷新与请求重试在拦截器中处理；普通错误提示由 Query/Mutation 的最终失败回调或直接调用方负责。

### 3.7 表单

- 使用 React Hook Form + Zod：在功能模块的 `lib/` 下定义 schema，并用 `z.infer` 导出表单类型；`useForm` 配合 `@hookform/resolvers/zod` 做校验。
- 提交逻辑放在 `onSubmit`，展示加载与错误状态；成功后视场景重置表单或关闭弹窗。服务端校验错误映射到对应字段并展示（字段级错误展示方式见 [3.9 错误处理](#39-错误处理)）。

### 3.8 路由

- 使用 TanStack Router，路由文件位于 `src/routes/`，通过 `createFileRoute` 定义；搜索参数用 Zod schema + `validateSearch` 校验。
- 在 `beforeLoad` 中做认证与重定向，避免不必要的请求；嵌套结构用布局路由与 `_authenticated` 等前缀，子路由通过 `<Outlet />` 渲染。
- 导航使用 `useNavigate` 或 `Link`，保持类型安全，避免直接操作 `window.location`。

### 3.9 错误处理

- **服务端错误**：统一使用 `handleServerError(error, fallbackMessage?)`，优先保留服务端具体原因。相同失败沿 `cause` 传播时只提示一次；不同操作即使文案相同也分别提示。禁止把完整 Axios 错误对象（可能包含凭据）直接写入控制台。
- **提示归属**：普通请求拦截器不弹 Toast。使用共享 `createAppQueryClient` 在 Query/Mutation 最终失败时提示；Mutation 自定义 `onError` 负责自己的提示或表单错误。自动重试期间和主动取消时不报错。`meta.errorToast: false` 关闭自动提示，页面仍可主动调用错误处理函数。
- **业务失败**：保留原始 API 响应契约；Query 使用 `requireServerSuccess` 检查 `success: false`，或在业务层用 `createServerError(response, fallbackMessage?)` 抛错并保留来源。直接请求须明确处理失败响应和 Promise 拒绝；需要展示失败状态的 Mutation 不得把失败结果当作保存成功。
- **认证兼容**：保留稳定错误码映射及 `AuthOperationError` 的安全消息，不解开其来源来展示被屏蔽的细节。维护既有刷新、跳转和一次性授权不重放约束。
- **展示**：使用 `toast.error` 等统一方式；路由级错误由 `errorComponent` 承接，提供友好错误页并记录便于排查的信息。
- **表单**：校验与服务端错误映射到字段后，在字段下方展示；使用 `form.setError` 等与表单库一致的方式。

### 3.10 样式

- 以 Tailwind 工具类为主，动态类名用 `cn()` 合并；非动态场景避免内联样式。
- 响应式采用移动优先与 Tailwind 断点（`sm:`、`md:`、`lg:` 等）；主题与暗色用 CSS 变量与 `dark:`，自定义样式集中在 `src/styles/`，组件内尽量少写自定义 CSS。

**画布描边（压在背景图上的文字与图标）**

`liquid-glass` 预设下壁纸是可换的照片，裸压在它上面的文字与图标需要反色描边兜住轮廓，否则换一张亮/暗的图就会糊掉或消失。变量在 `src/styles/theme-presets.css`：文字用 `--text-on-photo-shadow`，图标用 `--icon-on-photo-shadow`（`drop-shadow`，SVG 不吃 `text-shadow`）；浅色模式配白边、暗色模式配黑边。

- **判据只有一条：文字（或图标）背后有没有它自己带来的底。** 有底就不加 —— 面板、按钮、表格、弹窗、胶囊容器自己已经保证了可读性，再加一圈边只会让字糊成一团。
- 现在需要加的位置：公开页裸压的部分（hero、页脚、标题行）、组件壳的状态栏（文字与其中的图标）、桌面图标名、手机壳空态提示。
- 公开页与组件壳里的"自带底"区域用 `text-shadow: none` 显式豁免；玻璃面板的标记是 `surface-tint-*` 配方类。
- **渐变字（`bg-clip-text` + 透明填充）同样豁免**：它靠自身渐变撑对比度，`text-shadow` 会从字形四周透出来、等于给渐变套一圈白边；与面板同理，用 `text-shadow: none` 关掉。
- ⚠️ 表单控件（`button` / `input` / `select` / `textarea`）的 `text-shadow` 被浏览器 UA 样式重置成 `none`，继承传不进去：凡是靠"根容器设一次、后代继承"的写法，带文字的按钮必须显式补一条规则。
- 验收要量真实元素而不是只看根容器：`getComputedStyle(el).textShadow` 在按钮、图标上会给出与根容器不同的结果。

### 3.11 文件组织

- **功能模块**：置于 `src/features/<feature>/`，内含 `components/`、`lib/`、`hooks/`，以及按需的 `api.ts`、`types.ts`、`constants.ts`、入口组件等。
- **通用**：通用组件放 `src/components/`，通用工具与类型放 `src/lib/`；组件文件 PascalCase，工具/类型文件 kebab-case 或 `types.ts`，类型使用 PascalCase 命名并 `export type`。

### 3.12 可访问性

- 使用语义化 HTML（如 `header`、`nav`、`main`、`footer`），表单用 `label` 关联输入。
- 保证键盘可操作与焦点顺序合理；必要时使用 ARIA（如 `aria-label`、`aria-expanded`、`aria-hidden`）；装饰性图标加 `aria-hidden="true"`，重要信息提供文本等价。
- 对比度满足 WCAG 2.1 AA（正文至少 4.5:1）。

### 3.13 安全

- 认证与权限在路由与接口层校验；敏感操作增加二次确认等。
- 前后端均做数据校验（如 Zod），不信任仅前端校验；敏感信息不落前端存储，配置用环境变量，禁止硬编码密钥。
- 依赖 React 默认转义，慎用 `dangerouslySetInnerHTML`；跨域与 Cookie 使用 `withCredentials` 并按后端要求处理 CSRF。

### 3.14 测试

- 工具函数与纯逻辑优先单元测试（Vitest），测试文件 `*.test.ts`；组件用 React Testing Library 测交互与行为，避免测实现细节。
- 新增功能、修复缺陷或修改现有行为时，必须同步新增或更新测试；Bug 修复必须先编写能够稳定复现问题的失败用例，再实现修复并确认用例转为通过。
- 修改前端组件的布局、尺寸、滚动定位、焦点管理、键盘操作、选中状态、禁用状态、加载状态、空状态、错误状态或响应式行为时，必须补充对应的回归测试，覆盖本次变更保护的用户可见行为，防止后续调整重新引入问题。
- 功能模块或组件模块的测试必须放在该模块专属的 `__tests__/` 目录中，例如 `src/components/model-group-selector/__tests__/layout.test.ts`；禁止将新增测试文件与正式代码文件平铺在同一目录。
- 测试文件按被测职责命名，例如 `layout.test.ts`、`selection.test.ts`、`validation.test.ts`；一个测试文件只覆盖一个明确模块或职责，避免形成跨模块的超大测试文件。
- 每个测试用例应只保护一个可描述的行为，名称必须包含触发条件和预期结果；优先使用 Arrange、Act、Assert 的清晰结构，避免在单个用例中混合多个无关断言。
- 测试必须覆盖主要成功路径以及本次变更涉及的关键边界和失败路径，包括空数据、单项和多项数据、超长文本、无效输入、禁用状态、异步失败与降级逻辑；不得为了数量机械枚举不相关输入。
- 布局测试应断言明确且稳定的行为契约，例如固定尺寸、排列方向、溢出策略、滚动目标和降级路径；不要仅断言组件能够渲染，也不要依赖浏览器像素误差、浏览器私有实现或脆弱的完整 class 字符串快照。
- 组件交互测试应从用户视角查询元素并执行点击、输入、键盘和焦点操作，断言可见结果、可访问状态或对外回调；禁止直接断言组件内部 state、私有函数调用次数或无用户意义的 DOM 层级。
- 涉及可访问性的组件必须覆盖可访问名称、键盘可操作性，以及 `aria-expanded`、`aria-selected`、`aria-disabled`、`aria-invalid` 等与视觉状态一致的属性。
- 涉及 i18n 文案的测试优先通过稳定的角色、label 或翻译键语义定位元素，避免将某一种语言的完整展示文案作为与业务无关的脆弱断言；若翻译内容本身是契约，则应明确覆盖语言切换或 fallback 行为。
- 异步测试必须等待明确的界面状态或 Promise 结果，不得使用固定 `sleep`、依赖执行耗时或制造竞态；定时器、网络请求和浏览器 API 仅在必要边界进行可控 mock，并在每个用例后恢复。
- 优先测试真实代码路径；只有外部网络、时间、随机数、存储或浏览器 API 等不可控边界可以 mock。禁止 mock 被测模块自身，也不要通过复制生产逻辑到测试中计算期望结果。
- 测试数据应使用最小且具有业务含义的显式 fixture，测试内部必须独立初始化并清理全局状态、缓存、localStorage、mock 和定时器，确保用例可单独运行且不依赖执行顺序。
- 快照测试仅适用于稳定且人工可审查的结构输出；交互组件、复杂 DOM 和 Tailwind class 列表不得使用大范围快照代替行为断言。
- 关键流程补充集成与 E2E（如 MSW 模拟 API、Playwright/Cypress）；核心功能目标覆盖率 80% 以上，关注业务路径与关键分支。
- 测试必须保护真实用户行为、稳定 API 契约或明确回归路径；禁止为了覆盖率添加 smoke、sleep/timing、随机输入、日志输出或只证明代码运行的测试。
- 新增或大幅重写测试时优先使用 Vitest 与 React Testing Library 的标准断言和查询方式，避免手写通用断言辅助函数；只有表达项目特定业务不变量时才抽取测试 helper。
- 清理测试时先合并重复场景、删除不明不白的实现细节断言；若旧测试间接覆盖了真实契约，需替换为更小、更直接的行为测试。
- 提交前必须至少运行受影响测试文件，并根据影响范围执行相关测试集、`bun run typecheck` 和涉及文件的 lint；不得在未看到最新通过结果的情况下声明测试完成。

### 3.15 依赖管理

- 使用 **Bun**：`bun install`、`bun add <pkg>`、`bun add -d <pkg>`、`bun remove <pkg>`、`bun pm ls`、`bun update` 等。
- 新增依赖前评估维护情况、体积与许可；生产与开发依赖区分清楚，版本用 `^`/`~` 控制，定期更新以获取安全修复。

### 3.16 构建与部署

- 使用 Rsbuild，配置见 `rsbuild.config.ts`；脚本以 `package.json` 为准（如 `bun run dev`、`bun run build`、`bun run typecheck`、`bun run lint`、`bun run format`），包管理见 [3.15 依赖管理](#315-依赖管理)。
- 代码分割与懒加载策略见 [3.4 性能](#34-性能)；资源使用合适格式与压缩，环境变量用 `.env` 且以 `VITE_` 前缀，不在代码中硬编码。
- **发布前**：执行 typecheck、lint、format 检查，完成生产构建并检查产物体积与环境变量配置。

---

### 3.17 表面与主题变量

**"表面"指底色、边框、圆角、阴影、描边（ring）与背景模糊** —— 它们归设计系统（`components/ui/**`）与主题变量管，业务代码不自己写。

1. **业务代码给原语传 `className` 时只允许布局与尺寸**（`flex/grid/gap/w-*/min-w-*/max-w-*/max-h/overflow/sticky/p*-*`）；出现 `bg-<颜色>`、`border-<颜色>`、`ring-<颜色>` 即越权。
2. **表面颜色取语义变量**：`--surface-canvas / -panel / -dialog / -drawer / -control / -muted`、`--line-panel`（定义在 `styles/theme.css`，见第 5 条）。带透明度的浅底用 `surface-tint-*`。
3. **面板内部不画分隔线**（对话框 / 抽屉 / 卡片）：层次用留白、滚动边缘渐隐、底色档差表达；线只留给"面板轮廓"与"数据表格骨架"。表格表头底色由 `components/ui/table.tsx` 统一提供。
4. **一个用途只留一个组件**：状态标签用 `Badge` / `StatusBadge`（共用同一套尺寸）、提示用 `Alert`（含 `warning` / `success` / `info` 变体）、浮层只四种形态（居中 `Dialog` / 侧 `Sheet` / 底部 `Drawer` / `Popover`）。**缺变体就补变体，不要就地重画表面**。
5. **主题变量不要用 `var()` 转发**：自定义属性在**声明它的元素**上求值，`:root` 里的转发会固定成基础 token，预设块自己的覆盖再也进不来（实测：卡片底色掉回基础主题值）。要覆盖就在该块里直接写值。
6. **不要用自定义 `@utility` 替换 Tailwind 自带的颜色工具类**（同一层内相对次序不保证，实测会改变渲染结果）；自定义工具类只用于新增语义名。
7. **公开页**（`/`、`/pricing`、`/about`、`/privacy-policy`、`/model-health`、认证页）保留自身视觉风格，但圆角等"形状参数"跟随主题台阶。
8. **校验**：`bun run check:surfaces` 与冻结基线比对，新增越权即失败；**任何表面改动都要做像素回归**（同一批页面改动前后截图对比）——计算值相等不等于渲染一致。
10. **表面归属的第二把尺子**：`bun run check:theme` 守两条线 —— ① 组件里不得引用 `--glass-*`、不得写变量模糊；② `theme-presets.css` 里不得按单个 `data-slot` 声明 `background-color` / `backdrop-filter`、不得写死模糊半径（存量已冻结进基线）。要玻璃就改 token 或在壳层配方里加语义，别再往组件或个案补丁里塞值。
9. **壳层窗体表面**（窗口 / Dock / 桌面磁贴 / 桌面小部件 / 开始面板 / 抽屉 / 弹层遮罩）走另一档：组件侧只声明语义 —— 底色取 `bg-[var(--surface-panel | -dialog | -drawer)]`（这些变量只有琉璃预设半透明、其余预设实色，所以"透不透"跟着预设自动成立），并挂 `data-shell-surface='<名字>'`；**模糊只写在 `theme-presets.css` 的琉璃块里**，别在组件上写 alpha 或 `backdrop-blur`。业务代码不得自己写 `/50`~`/90` 这类 alpha，也不得引用 `--glass-blur-*`：这两样只在琉璃预设存在，其他预设会退化成"底色透出来、模糊也没有"（窗体看着像没有底）。新增预设不写这几条规则，默认即为实色档。手势（拖动/缩放）期间保持模糊，不要在组件里写 `backdrop-blur-none`（会被主题层规则压住）。窗体上也不要写元素级滤镜（`saturate-*` 这类会连窗体内的内容一起改色），质感只通过主题层的 `backdrop-filter` 表达。
11. **卡片档与浮层档分开**（2026-10-13 定）：**卡片**（`<Card>` 组件与自写 `bg-card` 的容器）统一走"薄白 + 壁纸直透"，**不参与玻璃模糊**——两个理由：① 同一页里 `<Card>` 与裸 `bg-card` 各带/不带模糊时，视觉白度会不一致，看着像两个白；② `backdrop-filter` 会沿嵌套**逐层累加**，卡里再放卡就是"糊上加糊"（背景先被窗口糊一次、又被卡糊一次，字都发虚）。**只有浮层**（`popover-content` / `dropdown-menu-content` / `dropdown-menu-sub-content`）保留模糊——它们盖在内容上、需要把背后压下去。窗体（iframe）内部的浮层同样不重复上模糊（`html.os-in-window` 块里已排除；注意窗口内容是 iframe，父页规则管不到里面，判断只能写在 iframe 内）。
12. **公开页不要加高彩度的色相光晕**（2026-10-13）：`hero` 那片 `radial-gradient(… oklch(0.72 0.18 250 …))` 彩度 0.18、hue 250 偏蓝青，在琉璃主题的半透明卡下面透出来会整片"泛青"，且一眼看不出是它——排查时先用**换纯色背景**的办法把叠加层逼出来（换白/黑各试一次），再逐层找是谁画的。

13. **固定尺寸的方形表面不要用 `rounded-{sm,md,lg,xl}`**：这些是 `calc(var(--radius) × k)` 台阶 —— 大圆角预设下 44px 的图标档片会被算成 ≈21px 圆角，**正好是边长一半 ⇒ 渲染成圆**（32px 的档片同样中招）。方形小件**取主题刻度里的小档**：头像 `rounded-sm`（0.6 × `--radius`，随「圆角」设置变），32px 档片 `rounded-[10px]`、44px 档片 `rounded-[14px]`（这两处是钉死的设计稿尺寸）。**不要用大档**（xl/2xl 在小方块上会到边长一半），**也不要写死 px/% 来代替主题刻度** —— 写死就跟主题脱钩：用户换「圆角」预设时它纹丝不动（10-25 因此被点：头像被写死成 `rounded-[30%]`）。
14. **抽屉与弹窗是两个 token，别互相顶用**：侧抽屉（`SheetContent`）取 `--surface-drawer`、居中弹窗（`DialogContent`）取 `--surface-dialog`；`--surface-overlay` 是"弹层薄遮罩"那一档（暗色实测 `oklch(.13 0 0 / .25)`，13% 亮度 + 25% 不透明），侧抽屉拿它当底 ⇒ 壁纸亮部直接透上来，整块看着**泛白**（暗色/亮色都如此，换张壁纸更明显）。判据：`getComputedStyle(panel).backgroundColor` 的**亮度与 alpha 都要对得上你要的那一档**。
15. **不要用 `gap-px` + `bg-border` 造"假分隔线"**：暗色 `--border` 是 16% 白，那层底板会把每个格子的缝画成一圈白线，同时把整块染亮 —— 看着像"一组卡整体泛白"（实测：模型信息块的两张卡被当成一块白板）。要分组就摆**兄弟卡**：每块 `surface-tint-20 rounded-lg border` + 容器 `space-y-2`；面板内部本就不画分隔线（见第 3 条）。
16. **选中等交互态必须有可见轮廓**：暗色里 `--input` 与底色同阶，`border-input` 等于没边框 —— 分段/标签页的选中项要么给 `border-foreground/25` + `bg-foreground/10`（`components/ui/tabs.tsx` 现按此），要么用与底色的**亮度档差**表达，不能只靠一个几乎同色的底。判据：截图里第一眼能不能指出选了哪个。


### 3.18 控制台应用页的约定（槽位 / 弹窗 / 列表）

- **`SectionPageLayout` 只渲染 `Title` / `Actions` / `Content` 三个槽的子元素**，其余一律不渲染
  （源码里 `Children.forEach` 只匹配这三种）。正文必须包在 `Content` 里；**弹窗、确认框也要放在
  `Content` 内部** —— 放外面组件根本不会挂载，表现为「页面空白」或「点了按钮没反应」。
- 新建/编辑用仓库的 `Dialog`（`@/components/dialog`，props：`open` / `onOpenChange` / `title` /
  `description` / `footer` / `contentClassName` / `contentHeight` / `bodyClassName`），
  不要自写内联表单；字段多的（如账户）用抽屉。
- 实体列表页统一用 `DataTablePage` + `useDataTable({ data, columns })` + `enableCardView` +
  `renderCard` + `cardGridClassName`（参照 `src/features/accounts/components/accounts-table.tsx`
  与 `account-card.tsx`），并给 `viewModeStorageKey` 记住用户的表格/卡片选择。
- `TooltipTrigger` 不接受 `asChild`，直接把子元素放进去。
- 任务类型的中文名走 `src/features/system-info/constants.ts` 的 `SYSTEM_TASK_TYPE_LABEL`；
  新增后端任务类型时要同时补这张表与语言包。
- 侧边栏模块开关的键有两份：`src/hooks/use-sidebar-config.ts` 的 `DEFAULT_SIDEBAR_MODULES` 与
  `src/features/system-settings/maintenance/config.ts` 的 `SIDEBAR_MODULES_DEFAULT`，**两份都要改**；
  新增应用要在 `src/app/manifest.tsx` 里挂 `visibility.module`。
- `APP_MANIFEST` 每条只能有一个 `visibility:` 键（写成两个后者覆盖前者，模块开关会静默失效）；
  应用图标记得加进文件顶部的 lucide 导入。
- 自检：**格式化用仓库自带的 oxfmt，不要用 prettier**（`bun x oxfmt -c .oxfmtrc.json --write <本次碰过的文件>`
  或先 `bun run format:check` 看差集；prettier 的默认是双引号 + 分号，与本仓库 `.oxfmtrc.json`（单引号、无分号）相反，
  跑它会把整份文件重排）+ `bun run typecheck`（= `tsgo -b`）；改完前端要跑
  `bun run build`，Go 侧 embed 的 `web-next/dist` 才会更新。

## 四、协作与提交

- 提交信息清晰、符合项目约定，描述变更内容与原因，中英文统一即可。
- 变更需经过代码审查，符合本文档规范，并关注质量、性能与安全。
- UI 变更完成前必须检查新增组件、基础组件导入及手写交互是否绕过已有业务封装；发现重复实现应在本次变更范围内改为复用。保留的新实现需在变更说明中说明能力缺口，typecheck、lint 和测试通过不能替代此项检查。
- 重大功能或规范变更时更新相关文档与 `AGENTS.md`。

---

## 更新日志

- **2026-01-28**：初始版本（国际化、代码、组件、类型等基础规范）。
- **2026-01-28**：补充状态管理、API、表单、路由、错误处理、样式、文件组织、可访问性、安全、测试、依赖与构建部署规范。
- **2026-01-29**：重组文档结构，合并重复内容，明确主次与交叉引用。
- **2026-01-31**：在 3.2 中补充「类型检查」要求：改动 TS/TSX 后须执行 typecheck 并修复至无错。
- **2026-06-21**：在 3.2 中补充「Lint 检查」要求：完成代码改动前须修复所涉及文件的所有 lint error。
- **2026-09-06**：明确组件复用的强制检索流程、业务封装优先级、新增条件、常用入口及审查要求。
- **2026-10-05**：新增 3.17「表面与主题变量」：表面归原语与主题变量、面板内部不画线、缺变体就补变体、主题变量不用 `var()` 转发、不替换自带颜色工具类，以及 `check:surfaces` + 像素回归两把尺子。
- **2026-10-13**：3.17 补第 9 条「壳层窗体表面」：窗体类表面的玻璃档只归琉璃预设，组件侧只写语义变量与 `data-shell-surface`。
