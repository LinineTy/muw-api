<div align="center">

<img src="./web-next/public/logo.png" width="112" alt="muw-api" />

# muw-api

**面向自建场景的 AI 网关** · 基于 new-api 的二次开发分支

<p>
  <img src="https://img.shields.io/badge/license-AGPL--3.0-blue.svg" alt="license">
  <img src="https://img.shields.io/badge/based%20on-new--api-4b5563.svg" alt="based on new-api">
  <img src="https://img.shields.io/badge/version-vYY.MM.DD.muw.N-0ea5e9.svg" alt="version">
</p>

</div>

---

`muw-api` 保留上游 [new-api](https://github.com/QuantumNous/new-api) 的全部基础能力 —— 统一网关、多渠道与模型管理、用户与计费、管理后台、各类上游协议的兼容层 —— 并在此基础上做了成体系的差异化演进：订阅与额度模型重做、表达式计费、风控与信誉分、模型健康监控、限流体系、界面主题与桌面壳、版本与更新机制等。

> 品牌、版权与归属归 new-api / QuantumNous 及 One API 所有。本分支在功能与界面上独立演进，不是上游的镜像。

1. [与上游的差别](#与上游的差别)
2. [构建与部署](#构建与部署)
3. [版本与更新](#版本与更新)
4. [许可与致谢](#许可与致谢)

---

## 与上游的差别

| 方向 | 本分支的形态 |
|---|---|
| **订阅与额度** | 四套独立额度计数器（总额度 / 周期重置 / 自然周 / 自然月）+ 套餐档位与互斥组 + 消费优先级 + 用户组升降级 + 自动续费 |
| **计费** | 表达式定价：一条表达式定义阶梯、缓存 / 图片 / 音频差异、时段折扣；系数即真实 `$/1M tokens` 价；配套可视化条件乘数编辑器 |
| **风控** | 信誉分（内容违规扣分、冻结阈值、保证书恢复）、标记词 AI 分析、敏感词默认只记录不拦截 |
| **认证与用户** | Passkey 免密、两步验证、自定义 OAuth（GitHub / Discord / OIDC / LinuxDO）、激活制注册、多维兑换码 |
| **模型与转发** | 视觉兜底、上下文窗口超限拦截、渠道内模型级禁用、供应商倍率同步、模型页与渠道页卡片视图 |
| **限流** | 三组 IP 维度限流可热改；订阅写操作与额度池按用户维度限流；模型请求按用户 / 分组配额 |
| **界面** | 琉璃（Liquid Glass）主题、全局背景图、多窗口桌面壳、自建组件库 |
| **运维** | schema 版本化迁移（跳过无意义的 AutoMigrate）、SQLite WAL 加固、SQLite / MySQL / PostgreSQL 三库支持、前后端回归测试覆盖 |

**删掉的上游功能**：Stripe / Creem / Waffo 等第三方支付渠道与 io.net 模型部署，只保留余额与在线支付。

**与上游不一致、同步前必读**：

- 本分支**有意删除**的上游文件与**保留自己实现**的文件（上游在同文件有改动），逐条记录在 [`docs/upstream-sync-v3-decisions.md`](./docs/upstream-sync-v3-decisions.md)。同步上游时先对照该文件，不要因为"上游有 / 上游改了"就自动采纳
- 渠道类型编号与上游不一致（62 / 63 = OpenCode Zen / Task Plugin，vLLM / SGLang 顺延 64 / 65），对照表见同一文件

## 构建与部署

构建与部署方式与上游一致，参见上游仓库与文档：

1. 上游仓库：<https://github.com/QuantumNous/new-api>
2. 上游文档：<https://docs.newapi.ai/>

### 本分支新增环境变量

| 环境变量 | 说明 | 默认 |
|---|---|---|
| `RECORD_PRE_CONSUME_ERROR_LOG` | 预扣费失败（余额 / 订阅 / 配额不足）错误日志开关。开启后在使用日志落一条错误记录，便于审计"谁在持续额度不足"。与上游 `ERROR_LOG_ENABLED` 相互独立：预扣费失败发生在选渠道之前，不经过通用错误日志路径 | `false` |

> **部署注意（LinuxDO 等级刷新）**：LinuxDO 的 OAuth 令牌以 AES-GCM 加密落库，密钥取自 `CRYPTO_SECRET`，未设置时回退 `SESSION_SECRET`。两者均未设置时每次启动密钥随机，容器重建后已存令牌无法解密 —— 此时刷新会跳过该用户，用户重新登录一次即自动写入新令牌恢复。建议固定设置 `CRYPTO_SECRET`。

## 版本与更新

- 版本号采用**日期制** `vYY.MM.DD.muw.N`（发版日期 + 当天序号），发版记录维护在 [`CHANGELOG.md`](./CHANGELOG.md)
- 更新检测读取 `UPDATE_CHECK_RELEASES_URL` 指向的 releases API；未配置时不访问任何更新源。分**稳定版**（默认，所有部署可见）与**开发版**（需在系统设置中打开开关）两个通道，各自取本通道内版本号最高的 release
- 版本号新旧比较兼容上游 semver 体系，从上游版本升级过来也能正确提示

## 许可与致谢

- 本项目以 **AGPL-3.0** 许可发布，详见 [`LICENSE`](./LICENSE)；二次开发与再分发同样受该许可约束
- 上游项目：[new-api](https://github.com/QuantumNous/new-api)（QuantumNous）→ [One API](https://github.com/songquanpeng/one-api)（songquanpeng）
- 商标、品牌与版权归各自所有者
