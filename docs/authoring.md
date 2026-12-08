---
type: index
status: Accepted
updated: 2026-12-09
---

# 文档写作与维护

## 职责分工

根仓按四类目录组织文档：

- `docs/spec/`：系统与接口应该满足什么行为、状态流转和验收场景。
- `docs/design/`：模块如何划分、数据归谁、调用关系怎么走。
- `docs/adr/`：重大技术选型的背景原因、对比取舍和演进影响。
- `docs/guide/` 与 `docs/development/`：开发者和运维人员的操作步骤、路线图与当前实施进展。

文档面向当前系统的开发和维护者：常规文档直接写现在的架构和规则；历史方案为什么被替换，统一记在 `docs/adr/`，不在 `spec/`、`design/`、`guide/` 或 `README.md` 里留“某阶段前暂留”之类的临时过渡说明。

## 格式与元数据

`docs/` 下的分类正文文件使用以下 Front Matter：

```yaml
---
type: spec | design | adr | guide | development
status: Draft | InReview | Accepted | Superseded
updated: YYYY-MM-DD
---
```

每次修改正文内容时同步更新 `updated` 日期；新增或重命名文档时同步更新所在分类的 `README.md` 和根仓 `mkdocs.yml` 导航。

## 写作要求

参考直接陈述与正向范围原则（[anti-defensive-writing](https://github.com/Kiterlin/anti-defensive-writing)），像工程师给同事写设计文档一样把话说清楚：

- **开头直接给结论和规则**：第一句话就写清模块职责、参数取值、前置条件或命令，省掉铺垫、免责声明和空泛背景。
- **用工程师日常中文**：写清具体模块名、函数、命令、状态码和字段，少用指代不明的代词；禁用生造词、套话和大厂汇报黑话。
- **正向写清适用范围**：直接定义“支持什么、按什么顺序执行、遇到错误返回什么状态码”，省去先否定再肯定的绕弯句式。
- **短段落与表格**：单段控制在 350 个可见字符以内，每段只讲一件事；3 项以上的并列配置、错误码或模块对照优先用 Markdown 表格。
- **代码与图表只放干货**：代码块标明语言，只保留需要执行的命令或关键接口签名；调用链路和状态流转可用 Mermaid 图表达。

## 术语与跨仓链接

业务和权限名词统一按 [docs/spec/terminology.md](spec/terminology.md) 使用标准叫法（例如用“有效校园资格”，不用已废弃的旧称呼）。

同一仓库内的文档使用相对路径互链；跨仓库链接写完整的 `https://github.com/StuHelper/<活跃仓库>/blob/develop/...` 地址，禁止链接到已合并归档仓库的可变分支或个人临时工作分支。

## 提交前检查

```bash
pnpm run check:docs
node scripts/docs.mjs
```

检查器会自动校验 Front Matter、段落长度、标题层级、表格格式、禁用句式、废弃术语、分类索引以及站内和跨仓链接锚点。
