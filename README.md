# on-the-go

on-the-go 是一个面向 SteamOS 的 Go 单文件维护工具。程序启动后会打开本地 Web 图形界面，后端和前端资源都编译在同一个二进制文件内。

## 已实现功能

- GitHub Release 自更新：在界面中配置 `owner/repo` 后，可检查并安装最新 Release 资产。
- 双系统导致的掉盘修复：查找默认 `Game` 分区 UUID，修改 UDisks2 polkit 策略，写入 `/etc/fstab`，并创建挂载目录。
- SteamOS 工具箱安装：执行 `curl -sL https://gitee.com/soforeve/plugin_patch/raw/master/install | sh -`。
- SteamOS 工具箱卸载：按需求文档执行同一条脚本命令。
- 点击操作、方向键焦点移动、手柄 D-pad/摇杆选择与 A 键确认。

## 打包

在 Windows PowerShell 中执行：

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build-linux.ps1
```

在 Linux/macOS shell 中执行：

```bash
./scripts/build-linux.sh
```

输出文件：

```text
dist/on-the-go-linux-amd64
```

这个文件就是最终交付物，不需要额外的前端文件或 Go 依赖。

## 在 SteamOS 上运行

```bash
chmod +x ./on-the-go-linux-amd64
./on-the-go-linux-amd64
```

程序会监听本机地址并自动打开浏览器。也可以用 `--no-browser` 只打印访问地址。

```bash
./on-the-go-linux-amd64 --no-browser
```

涉及系统文件写入时，界面中的“管理员密码”会传给 `sudo -S` 使用；如果程序以 root 运行或 sudo 凭据已经缓存，可以留空。

## GitHub Release 更新约定

仓库地址确定后，在界面设置中填写：

- `GitHub owner`
- `GitHub repo`

Release 中建议上传单文件资产：

```text
on-the-go-linux-amd64
```

更新器会选择名称中包含 `linux` 与 `amd64`/`x86_64`/`x64` 的单文件二进制资产，并替换当前程序。安装后重启 on-the-go 生效。

## 掉盘修复行为

默认盘符名称是 `Game`，可在界面修改。默认系统根路径是 `/`。

执行时会：

1. 查找盘符名称匹配的分区并读取 UUID。
2. 执行 `sudo steamos-readonly disable`。
3. 将 `UDisks2.policy` 中的 `<allow_active>auth_admin_keep</allow_active>` 改为 `yes`。
4. 在 `fstab` 中写入或更新 `UUID=... /run/media/deck/Game ntfs defaults,nofail 0 0`。
5. 创建 `/run/media/deck/Game`。
6. 在日志中提示打开 Steam，将该路径加入存储空间并设为默认。

写入系统文件前会创建类似下面的备份：

```text
<原文件>.on-the-go.20260622010101.bak
```
