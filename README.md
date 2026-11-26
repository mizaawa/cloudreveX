[中文版本](README_zh-CN.md)

<h1 align="center">
  <br>
  <a href="https://github.com/mizaawa/cloudreveX"><img src=".github/logo192.png" alt="CloudreveX logo" width="150"/></a>
  <br>
  CloudreveX
  <br>
</h1>
<h4 align="center">Self-hosted file management system with multi-cloud support.</h4>

<p align="center">
  <a href="https://github.com/mizaawa/cloudreveX/releases">
    <img src="https://img.shields.io/github/v/release/mizaawa/cloudreveX?include_prereleases" alt="CloudreveX release" />
  </a>
</p>
<p align="center">
  <a href="https://github.com/mizaawa/cloudreveX">Repository</a> •
  <a href="https://github.com/mizaawa/cloudreveX/issues">Issues</a> •
  <a href="https://github.com/mizaawa/cloudreveX/discussions">Discussion</a> •
  <a href="https://docs.cloudreve.org">Upstream documentation</a> •
  <a href="https://github.com/mizaawa/cloudreveX/releases">Download</a>
</p>

CloudreveX is a fork of [Cloudreve](https://github.com/cloudreve/Cloudreve). The implemented community features in this repository are available without a paid license. Account permissions, storage quotas, and administrator settings still apply.

Some upstream Pro entries were promotional placeholders rather than working features in this source tree. This fork does not include implementations of payments, audit logs, external SSO, or abuse reports; removing a paid prompt does not implement those services. Third-party storage and external services may have their own fees.

## :sparkles: Features

- :cloud: Support storing files into Local, Remote node, OneDrive, S3 compatible API, Qiniu Kodo, Aliyun OSS, Tencent COS, Huawei Cloud OBS, Kingsoft Cloud KS3, Upyun.
- :outbox_tray: Upload/Download in directly transmission from client to storage providers.
- 💾 Integrate with Aria2/qBittorrent to download files in background, use multiple download nodes to share the load.
- 📚 Compress/Extract/Preview archived files, download files in batch.
- 💻 WebDAV support covering all storage providers.
- :zap:Drag&Drop to upload files or folders, with parallel resumable upload support.
- :card_file_box: Extract media metadata from files, search files by metadata or tags.
- :family_woman_girl_boy: Multi-users with multi-groups.
- :link: Create share links for files and folders with expiration date.
- :eye_speech_bubble: Preview videos, images, audios, ePub files online; edit texts, diagrams, Markdown, images, Office documents online.
- :art: Customize theme colors, dark mode, PWA application, SPA, i18n.
- :rocket: All-in-one packaging for the included server and web interface.
- 🌈 ... ...

## :hammer_and_wrench: Deploy

Download CloudreveX from [this repository's releases](https://github.com/mizaawa/cloudreveX/releases). The upstream [Getting started](https://docs.cloudreve.org/overview/quickstart) guide describes the general local deployment process; use CloudreveX release files for this fork's behavior.

For production configuration, refer to the upstream [Deploy](https://docs.cloudreve.org/overview/deploy/) guide. Upstream binaries and Docker images are separate distributions and do not contain this fork's changes.

## :gear: Build

Clone [mizaawa/cloudreveX](https://github.com/mizaawa/cloudreveX) with its submodules to build this fork. The upstream [Build](https://docs.cloudreve.org/overview/build/) guide explains the build dependencies and process.

## :rocket: Contributing

See [Contributing](CONTRIBUTING.md) to contribute to CloudreveX. Report this fork's issues and submit pull requests in [this repository](https://github.com/mizaawa/cloudreveX).

## :alembic: Stacks

- [Go](https://golang.org/) + [Gin](https://github.com/gin-gonic/gin) + [ent](https://github.com/ent/ent)
- [React](https://github.com/facebook/react) + [Redux](https://github.com/reduxjs/redux) + [Material-UI](https://github.com/mui-org/material-ui)

## :scroll: License

[GPL-3.0](LICENSE). CloudreveX retains the original Cloudreve copyright and license notices.
