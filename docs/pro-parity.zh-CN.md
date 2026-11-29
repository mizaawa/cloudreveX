# CloudreveX 功能与验收清单

2026-11-29 对照 [官网价格页](https://cloudreve.org/pricing#pro) 的五个标签，区分软件功能与供应商授权。稳定版 4.19.1；本分支已合入上游 `f64017ed`，保留社区前端 `19da0fe1`。本分支不是官方 Pro 发行版。

|编号|额外能力|本分支状态 / 已验证范围|
|--:|---|---|
|1|分享链接内上传、修改和删除|未实现，外部分享仍为只读|
|2|收费分享，使用支付或积分购买|未实现|
|3|按用户、用户组及访客设置文件或目录权限|未实现细粒度 ACL|
|4|单独启用匿名分享写入|未实现，未放开匿名写入|
|5|新用户默认分享|已实现；注册事务创建指向有效公开分享的快捷方式，不复制内容|
|6|同组可用多个存储策略|已实现；验证允许列表与组外拒绝|
|7|目录策略绑定与继承|已实现；验证子目录上传、取消绑定及 WebDAV 文件读回|
|8|加权负载均衡策略|已实现；测试覆盖权重边界、禁用成员、真实 WebDAV 上传；未做第三方云存储联调|
|9|已有文件或目录跨策略迁移|未实现；挂载不会搬动旧文件|
|10|多账号切换|已实现；浏览器验证切换往返、刷新和账号目录隔离|
|11|Logto 单点登录|未实现、未联调|
|12|通用 OIDC 单点登录|未实现、未联调；站点提供 OAuth 不等于支持外部 IdP 登录|
|13|QQ 互联登录|未实现、未联调|
|14|注册邮箱白名单和黑名单|已实现；服务端验证，支持国际化域名，拒绝规则优先|
|15|容量包商店|未实现|
|16|会员商店与到期恢复用户组|未实现|
|17|容量、会员、积分兑换码|未实现|
|18|积分充值、消费及分享分成|未实现；没有模拟网关或真实商户通过记录|
|19|活动、文件操作及后台审计记录|已接入登录、提交后的文件事件、后台操作尝试及查询界面；验证归档、删除已归档记录及普通账号隐私过滤；不称为完整法证审计|
|20|登录时展示站点公告|已实现；按站点、用户和内容记录确认，验证刷新不重复出现|
|21|按用户组选择任务节点|已接入离线下载、压缩、解压；验证主节点实际执行压缩并从 ZIP 读回正确字节，未联调多个从机或下载器|
|22|官方 iOS VOL 批量授权购买资格|厂商授权，不是二开服务器可授予的功能|
|23|举报用户或分享、管理员处理|已实现；验证用户举报、管理员处理结果持久化及分享举报驳回|

额外范围：组固定侧栏分享已接入；现有导入路径未重新完整验收。按 ACL 展示「与我共享」、独立列举与转分享权限、目录直链、OIDC 多实例及初始组映射、支付渠道与人工履约未完成验收。

## 构建、验收和恢复

1. 克隆分支并执行 `git submodule update --init --recursive`，运行 `python .build/build_web.py 4.19.1-cloudrevex.parity`。构建会将公开子模块、补丁及 `.build/overlay` 合成同一应用，不需要私有代码。
2. `go build -ldflags "-X github.com/cloudreve/Cloudreve/v4/application/constants.BackendVersion=4.19.1-cloudrevex.parity -X github.com/cloudreve/Cloudreve/v4/application/constants.LastCommit=$(git rev-parse HEAD)" -o tmp/cloudrevex_parity.exe .`
3. `go vet ./...`、`go test -count=1 ./...`、`pwsh -File .build/smoke-test.ps1 -ExecutablePath tmp/cloudrevex_parity.exe`。前端构建工作目录另外运行 `node node_modules/typescript/bin/tsc --noEmit` 与 `node node_modules/eslint/bin/eslint.js src --max-warnings 0`；生产构建成功不足以证明两者通过。
3. 安装 Python `playwright==1.60.0` 和 Chromium；Windows 有 Edge 时执行 `python .build/parity_e2e.py tmp/cloudrevex_parity.exe 4.19.1-cloudrevex.parity --channel msedge`。使用 Playwright 的 Chromium 时省略 `--channel msedge`。每次使用新临时目录与端口。`tmp/parity-logs/acceptance.json` 含二进制 SHA-256 和实际通过的检查；只按该次运行的 `passed` 判断整套结果。
4. 升级前停服，备份数据库（若存在 SQLite WAL/SHM 文件要一并备份）、配置、数据目录和旧二进制。先在数据库副本上启动验证。需要回滚时恢复同一时间点的完整备份；只切回旧分支不会回滚数据库。跨数据库用例只在新建专用测试库运行。
