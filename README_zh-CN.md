[English Version](README.md)

<h1 align="center">
  <br>
  <a href="https://github.com/mizaawa/cloudreveX"><img src=".github/logo192.png" alt="CloudreveX logo" width="150"/></a>
  <br>
  CloudreveX
  <br>
</h1>

<h4 align="center">支持多家云存储驱动的公有云文件系统.</h4>

<p align="center">
  <a href="https://github.com/mizaawa/cloudreveX/releases">
    <img src="https://img.shields.io/github/v/release/mizaawa/cloudreveX?include_prereleases" alt="CloudreveX release" />
  </a>
</p>
<p align="center">
  <a href="https://github.com/mizaawa/cloudreveX">仓库</a> •
  <a href="https://github.com/mizaawa/cloudreveX/issues">问题反馈</a> •
  <a href="https://github.com/mizaawa/cloudreveX/discussions">讨论</a> •
  <a href="https://docs.cloudreve.org">上游文档</a> •
  <a href="https://github.com/mizaawa/cloudreveX/releases">下载</a>
</p>

CloudreveX 是 [Cloudreve](https://github.com/cloudreve/Cloudreve) 的分支。本仓库已实现的社区版功能无需付费许可证即可使用，账号权限、存储配额及管理员设置仍然生效。

本开发分支实现了部分扩展功能，包括多账号、公告、注册过滤、活动记录、举报、任务节点选择和存储策略。支付、外部单点登录和协作 ACL 尚未完成；逐项状态、测试与未实现范围见[功能与验收矩阵](docs/pro-parity.zh-CN.md)。

## :sparkles: 特性

- :cloud: 支持本机、从机、七牛 Kodo、阿里云 OSS、腾讯云 COS、华为云 OBS、金山云 KS3、又拍云、OneDrive (包括世纪互联版) 、S3 兼容协议 作为存储端
- :outbox_tray: 上传/下载 支持客户端直传，支持下载限速
- 💾 可对接 Aria2/qBittorrent 离线下载，可使用多个从机节点分担下载任务
- 📚 在线 压缩/解压缩/压缩包预览、多文件打包下载
- 💻 覆盖全部存储策略的 WebDAV 协议支持
- :zap: 拖拽上传、目录上传、并行分片上传
- :card_file_box: 提取媒体元数据，通过元数据或标签搜索文件
- :family_woman_girl_boy: 多用户、用户组、多存储策略
- :link: 创建文件、目录的分享链接，可设定自动过期
- :eye_speech_bubble: 视频、图像、音频、 ePub 在线预览，文本、Office 文档在线编辑
- :art: 自定义配色、黑暗模式、PWA 应用、全站单页应用、国际化支持
- :rocket: 将本仓库包含的服务端与网页界面 All-in-One 打包
- 🌈 ... ...

## :hammer_and_wrench: 部署

请从[本仓库的发布页面](https://github.com/mizaawa/cloudreveX/releases)下载 CloudreveX。上游的[快速开始](https://docs.cloudreve.org/overview/quickstart)介绍了通用的本地部署流程；要使用本分支的修改，请使用 CloudreveX 发布文件。

生产环境配置可参考上游的[部署](https://docs.cloudreve.org/overview/deploy/)指南。上游的可执行文件和 Docker 镜像是独立发行版，不包含本分支的修改。

## :gear: 构建

请克隆 [mizaawa/cloudreveX](https://github.com/mizaawa/cloudreveX) 及其子模块来构建本分支。构建依赖和通用流程可参考上游的[构建](https://docs.cloudreve.org/overview/build/)指南。

## :rocket: 贡献

如果你有兴趣为 CloudreveX 贡献代码，请参考[贡献指南](CONTRIBUTING.md)。本分支的问题反馈和拉取请求请提交至[本仓库](https://github.com/mizaawa/cloudreveX)。

## :alembic: 技术栈

- [Go](https://golang.org/) + [Gin](https://github.com/gin-gonic/gin) + [ent](https://github.com/ent/ent)
- [React](https://github.com/facebook/react) + [Redux](https://github.com/reduxjs/redux) + [Material-UI](https://github.com/mui-org/material-ui)

## :scroll: 许可证

[GPL-3.0](LICENSE)。CloudreveX 保留 Cloudreve 原有的版权和许可证声明。
