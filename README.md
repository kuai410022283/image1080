# image1080 — Go 版批量图片按设备尺寸转换

[![Build](https://github.com/kuai410022283/image1080/actions/workflows/build.yml/badge.svg)](https://github.com/kuai410022283/image1080/actions/workflows/build.yml)

独立目录、无需 Python 的单文件程序。自动识别图片宽高比，按设备类型转换为指定尺寸，输出 **JPG/PNG**、单张≤5MB，分别保存到 `desktop/`、`tablet/`、`mobile/` 三个文件夹。

## 下载预编译版本

前往 [Releases](https://github.com/kuai410022283/image1080/releases) 下载对应平台的压缩包：

| 平台 | 压缩包 | 说明 |
|------|--------|------|
| Windows x64 | `image1080-windows-amd64.zip` | 含 `image1080.exe` 和 `一键转换1080p.bat` |
| Windows ARM64 | `image1080-windows-arm64.zip` | 适用于 ARM 架构 Windows |
| Linux x64 | `image1080-linux-amd64.tar.gz` | 大多数 Linux PC/服务器 |
| Linux ARM64 | `image1080-linux-arm64.tar.gz` | ARM64 Linux（如树莓派 64 位） |
| macOS Intel | `image1080-darwin-amd64.tar.gz` | Intel 芯片 Mac |
| macOS Apple Silicon | `image1080-darwin-arm64.tar.gz` | M1/M2/M3 芯片 Mac |

Linux/macOS 下载后需要赋予执行权限：`chmod +x image1080-linux-amd64`，然后运行 `./image1080-linux-amd64`。

每次推送 `v*` 标签会自动构建并发布 Release；日常推送会运行测试并生成可下载的构建产物（Actions 页面 Artifacts）。

## 设备规格

| 类型 | 目标尺寸 | 宽高比 | 判定区间（原图宽/高） | 输出目录 |
|------|----------|--------|----------------------|----------|
| 桌面 desktop | 1920×1080 | 1.778 (16:9) | ≥ 1.540 | `desktop/` |
| 平板 tablet | 1600×1200 | 1.333 (4:3) | 0.785 ~ 1.540 | `tablet/` |
| 手机 mobile | 750×1624 | 0.462 (竖屏) | < 0.785 | `mobile/` |

**识别方案**：用对数宽高比分类。竖屏图（比例 < 0.785）自动归手机，横屏图再按 4:3 / 16:9 区分平板与桌面。这天然实现了"桌面/平板过滤掉手机图"——`--profile desktop` 只处理实际判定为桌面的图片，`--profile tablet` 同理。

## 目录结构

```
image1080/
├── cmd/image1080/main.go          # 程序入口 / CLI
├── internal/config/               # 配置、设备规格与分类器（含测试）
│   ├── config.go
│   └── profile.go
├── internal/convert/              # 解码、分类、缩放、编码（含测试）
│   ├── convert.go
│   └── encode.go
├── config.example.json
├── 一键转换1080p.bat
├── image1080.exe                  # 编译好的单文件程序
└── README.md
```

## 快速开始

**最简单**：把 `image1080.exe` 和 `一键转换1080p.bat` 复制到图片所在目录，双击 bat。程序自动分类并把结果放到三个子目录。

```powershell
.\image1080.exe                              # 默认：auto / contain / png / 5MB
.\image1080.exe --profile mobile             # 只处理手机端图片
.\image1080.exe --profile desktop --format jpg
.\image1080.exe --dir "D:\Photos" --recursive    # 递归子目录（示例路径）
.\image1080.exe -h                           # 查看所有参数
```

## 参数

| 参数 | 默认值 | 说明 |
|------|--------|------|
| `--dir` | exe 所在目录 | 源目录 |
| `--out` | 源目录 | 输出根目录；图片进入其下 desktop/tablet/mobile 子目录 |
| `--profile` | auto | `auto` 自动识别全部；或 `desktop`/`tablet`/`mobile` 只处理该类 |
| `--fit` | contain | `contain` 等比完整缩放 + 透明留边（默认，不裁剪不变形）；`cover` 裁剪填满；`stretch` 拉伸 |
| `--format` | png | 默认 PNG（支持透明留边）；`jpg`/`auto` 仍可用 |
| `--max-mb` | 5 | 单张体积上限 MB |
| `--quality` | 95 | JPG 起始质量，超限自动下调 |
| `--bg` | 00000000 | 背景色 `RRGGBB`/`RRGGBBAA`/`R,G,B`/`R,G,B,A`；默认透明 |
| `--recursive` | 关 | 递归处理子目录 |
| `--skip-existing` | 关 | 跳过已存在文件 |
| `--workers` | CPU 核心数 | 并发数 |
| `--config` | exe 旁 config.json | 配置文件路径 |
| `--version` | — | 显示版本 |

## 配置文件

复制 `config.example.json` 为 `config.json`，与 exe 放一起。命令行参数优先于配置文件。

## 行为说明

- **尺寸保证**：desktop=1920×1080，tablet=1600×1200，mobile=750×1624，均精确输出。
- **过滤**：`--profile <类型>` 时，程序先按宽高比判断每张图的实际类型，只处理匹配项；例如 `--profile mobile` 会跳过所有桌面和平板图片。
- **同名冲突**：`1.jpg` 与 `1.png` 同时存在时，输出分别为 `1_jpg.png` 与 `1.png`（.png 源文件保留原名），不会互相覆盖。
- **透明留边**：默认 `contain` + PNG 输出，留边为透明；若想无留边可 `--fit cover`（会裁剪）或 `--fit stretch`（会变形）。
- **体积控制**：PNG 超限自动量化为索引色；JPG 超限自动降质量，均保持目标尺寸。
- **排除输出目录**：三个输出子目录中的图片不会被重复处理。

## 从源码构建 / 测试

```powershell
go test ./...
go build -o image1080.exe ./cmd/image1080
```

依赖：Go 1.27+ 与 `github.com/disintegration/imaging`（首次构建自动下载）。

## 开源协议

本项目采用 [MIT License](LICENSE) 开源协议。

## 分类阈值来源（供复核）

基于三种目标宽高比的对数中点：

```
desktop ln(1920/1080) = +0.5754
tablet  ln(1600/1200) = +0.2877   中点 = +0.4315 → 宽高比 1.5396
mobile  ln(750/1624)  = -0.7726   中点 = -0.2424 → 宽高比 0.7847
```

即：宽高比 < 0.7847 判手机，0.7847~1.5396 判平板，≥1.5396 判桌面。这样 16:9 横图、4:3 横图、9:16 竖图能稳定区分，且不会对按比例缩放过的图片误判。
