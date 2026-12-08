---
type: adr
status: Accepted
updated: 2026-12-09
---

# 决策记录

| 主题 | 内容 |
| --- | --- |
| [0001：独立运行官方 Casdoor 镜像](0001-official-casdoor-image.md) | 身份服务制品与运维边界 |
| [0002：按任务选择 CI runner](0002-runner-placement.md) | 按仓库可见性调度检查与镜像发行，私有缓存由站点服务隔离 |
| [0003：采用 project-docs-starter 文档架构](0003-documentation-architecture.md) | 分类、导航、状态、模板与检查方式 |
| [0004：按业务模块采用多仓库](0004-modular-multi-repository.md) | 模块数据与接口归属、公私仓可见性和独立维护边界 |
| [0005：使用 Mani 管理开发工作区](0005-mani-workspace.md) | 统一仓库清单、主机工具与独立任务工作树 |
| [0006：全栈行业标准库、管理端轻量化、三级缓存与风控边界](0006-standard-stack-and-admin-architecture.md) | 废除 NIH 与零依赖教条，确立标准库栈、剥离 Vben、L1/L2/L3 缓存与风控闭环 |

新增主题使用[分类模板](TEMPLATE.md)，并同步维护[文档导航](../README.md)。
