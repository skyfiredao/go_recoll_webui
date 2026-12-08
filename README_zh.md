# go_recoll_webui

[English](README.md) | **中文**

一个轻量、单文件二进制的 Web 界面，用于搜索和浏览由 **Markdown** 和 **HTML** 文件
组成的目录树，底层由 [Recoll](https://www.recoll.org) 全文索引驱动。

它是 Python 版 [recoll-webui](https://framagit.org/medoc92/recollwebui) 的 Go 重写：
搜索通过 `recollq` 命令行工具执行（不依赖 Recoll 的 Python 绑定），Markdown 用
[goldmark](https://github.com/yuin/goldmark) 渲染，Joplin 导出的 HTML 提取正文，
搜索预览会高亮查询关键词。

## 功能

- **全文搜索**：通过 `recollq` 搜索 Markdown 和 HTML 文件。
- **排序**：按相关度、日期、路径、文件名、大小、作者排序（升序/降序）。
- **目录过滤**：将搜索限定在某个子目录。
- **日期范围过滤**（起始 / 结束）。
- **结果预览**：独立的新标签阅读页，保留正文排版和页内目录；命中导航浮动在文章容器右上角，位置条沿文章右侧显示匹配分布，均随文章宽度对齐，点击标记定位命中。不带侧栏、全局搜索或跳离预览的应用导航。
- **页面渲染**：`.md` 用 goldmark（CommonMark）渲染；Joplin `.html` 提取正文。
- **Wiki 浏览**：目录树记住当前标签页的展开状态和滚动位置，高亮正在阅读的文件；
  根目录、上级目录和路径导航只定位左侧目录，不替换正在阅读的正文。
  旧 `/browse` 地址返回主界面并定位目录，不再显示目录列表页。支持页内目录（TOC）及窄屏阅读布局。
- **统一搜索栏**：阅读和浏览页面均可搜索；日期范围支持日历选择及键盘输入。
- **人工词典内链**：SQLite 保存人工词条、别名和手动关联；文档扫描不生成词条。正文匹配唯一文档时直接链接，多目标时在原文处弹出包含标题及完整路径的选单。
- **下载**原始文件。
- **CSV / JSON API**：与 Python 版 recoll-webui 的接口兼容——`GET /json` 返回
  `{"query": {...}, "results": [...]}`，`GET /csv` 返回表头行加数据行。两者都接受与
  `/search` 相同的查询参数（`q`、`dir`、`sort`、`desc`、`after`、`before`）。
- **结果列表**显示每条结果的序号、作者、日期、MIME 类型、所在目录（带链接，并按
  公共路径前缀缩短显示）、折叠的重复文档数，以及 阅读 / 高亮预览 操作。
  仅在配置有效 HTTP/HTTPS 路径映射时显示“外部打开”，不再提供失效的本地文件链接。
- **路径重写（mounts）**：把本地 `file://` 路径映射成可浏览的 URL（如
  `https://server/docs`）用于“打开”链接，可在设置页按每个 top 目录配置，或通过
  `recoll.conf` 的 `webui_mount_*` 配置。
- **点击标题动作可配**：阅读 / 高亮预览 / 下载 / 外部打开（无有效 mount URL 时回退到阅读）。
- **设置页**（cookie 持久化）：每页结果数、最大结果数、摘要上下文/字符数、
  文件夹下拉层数、默认排序/顺序、词干开关、折叠重复、时间格式、CSV 字段、
  点击标题动作、以及 mounts。
- **管理员选项**（从 `recoll.conf` 读取）：`webui_maxperpage`（每页上限）、
  `webui_defaultsort`、`webui_nojsoncsv`（禁用 CSV/JSON 接口）、
  `webui_nosettings`（隐藏设置页）、`noresultlinks`（隐藏结果操作链接）、
  `logquery`（记录每次查询）。
- **OpenSearch** 描述文件（`/osd.xml`），支持浏览器地址栏搜索。
- **Joplin 模式**：直接从 Joplin SQLite 数据库（只读）提供笔记正文，无需导出
  文件——见下文“Joplin 模式”。
- **Draftnote 临时笔记区**：独立接入 Git，支持 PIN 解密、格式识别、历史版本查看与解密后的正文对比，不自动进入正式文档搜索。
- **零第三方服务**：一个静态 Go 二进制 + `recollq` 工具。

## Docker 部署

镜像包含 Go Web 服务、Git、Recoll 命令行工具和 Markdown/HTML 索引所需的运行环境。
宿主机只需要 Docker 和 Compose，不需要安装 Go 或 Recoll。

在本项目目录执行：

```sh
export DATA_DIR="$HOME/workspace/data"
export LOCAL_UID="$(id -u)"
export LOCAL_GID="$(id -g)"
mkdir -p "$DATA_DIR/documents"
docker compose up --build -d
```

默认挂载宿主机 `~/workspace/data`。将正式 Markdown/HTML 文档放入 `$DATA_DIR/documents/`，访问 <http://127.0.0.1:8080>。
可将 `DATA_DIR` 改为已有数据根目录的绝对路径；已有文档应放在该目录的 `documents/` 下。
默认端口是 8080，若已被占用，可设置 `WEB_PORT` 为其他端口。
容器按指定的宿主机 UID/GID 运行，该用户需要能读取文档并写入数据目录。

一个宿主机数据目录对应容器内的 `/data`：

| 子目录 | 内容 |
|--------|------|
| `documents/` | 正式文档，唯一的浏览和索引根目录 |
| `recoll/` | 自动生成的 Recoll 配置、索引和索引状态 |
| `config/` | 服务端接入配置；`draftnote.json` 包含 Git 凭证与 PIN，文件权限为 0600 |
| `draftnote/` | 独立 Git 缓存及临时正文对比文件，不参与 Recoll 索引 |
| `wiki.db` | 人工词典、文档元数据和关联关系，权限 0600，不保存文档正文 |

首次索引成功后才启动 Web 服务；首次索引失败则容器退出。
随后默认每 60 秒执行一次增量索引，前一次完成后才计时，不会并发启动多个索引任务。
可通过 Compose 的 `INDEX_INTERVAL` 环境变量设置正整数秒数。
增量索引失败会记录日志并在下个周期重试，Web 服务保持运行，但搜索可能暂时过期。
`recoll/recoll.conf` 由容器启动脚本管理，每次启动重新生成，不应手工修改。
索引不跟随文档中的符号链接，不索引 `.git`，也不会索引 `config/`。

查看日志和停止服务：

```sh
docker compose logs --tail=50
docker compose down
```

停止或重建容器不会删除宿主机数据。备份时先停止容器，再备份整个数据根目录。
版本回退只切换到此前的镜像，保留当前数据目录；恢复备份是单独的数据恢复操作。
镜像回退不会撤销已经推送到 Git 的笔记修改。
不要让多个容器同时写入同一个数据目录。
本应用没有登录鉴权；Compose 默认仅绑定宿主机回环地址，对外提供服务应使用带访问控制及 TLS 的反向代理。
不要把 Draftnote 缓存、配置或未发布内容放进 `documents/`。备份的数据根目录包含接入凭证，需限制备份访问权限。

### Draftnote 接入

左侧以分隔线保留两个独立部分：Draftnote 目录和只读正式文档目录。
Draftnote 使用普通目录样式，展开后按 App 的原始 tag 显示子目录，
包括全部笔记、未分类、各标签和只读回收站；多标签笔记出现在各自分类下。
展开目录不切换右侧页面，选择笔记后才显示相应内容。
文章切换只更新右侧内容，左侧目录节点、展开状态和滚动位置保留；地址栏及前进后退同步更新。
进入“设置 → Draftnote 接入”，填写 HTTP/HTTPS Git 地址、分支（默认 `draftnote`）、
用户名、Token/密码，以及加密笔记所需的 6 位 PIN，点击“保存并连接”。
后续通过临时笔记区的“立即同步”手动更新，本阶段不自动轮询远端。
Token/PIN 不回填、不存入 Cookie；留空保留原值，勾选清除才会删除保存值。
搜索与阅读偏好仍独立保存在当前浏览器。

临时笔记区支持旧版明文字符串、明文分段数组和 `aes-gcm-siv-v1` 加密分段。
错误 PIN、损坏数据和未知版本会明确显示错误，不把密文作为正文。
历史页沿用 App 的版本列表和差异面板，选择版本即与其上一版比较，首版与空正文比较；
新增行绿色、删除行红色，保留变化附近三行上下文。历史版本若使用不同 PIN，
需要在设置中提供对应 PIN，历史版本本身只读。
Git 仓库改名或切换分支后使用独立缓存，不会混用旧来源的笔记。

当前且可解密的非回收站笔记提供“编辑笔记”，支持 CodeMirror 正文编辑、标签修改、
Markdown/Mermaid 框图预览和代码高亮。标签沿用 App 的标签块输入，Enter、逗号、Tab 或失焦提交，
空输入时退格删除最后一个标签，也可点击标签上的 ×。框图保留 Mermaid 原生样式与 HTML 标签布局，
在禁用脚本和外部资源的隔离框中显示。点击“保存并推送 Git”（或 Ctrl/Cmd+S）会直接
提交并推送配置的分支，只有远端确认后才标记成功。现有 JSON 中未编辑的字段保持不变。
远端同一笔记变化会显示冲突，不强推；失败时保留编辑内容，离开页面前提示未保存。
正文不存入浏览器 localStorage/sessionStorage，关闭后不保证保留未保存编辑。
正式文档仍只读；本轮不提供新建、删除、置顶、历史恢复或发布操作。
编辑器和图表资源随应用本地提供，不使用 CDN；Docker 构建包含前端资源构建阶段。

非 Docker 运行时，通过 `-data-dir` 指定应用数据根目录，并安装 Git；
`-topdir` 应仅指向该根目录的 `documents/`，不能指向整个数据根目录。
未启用或初始化失败的 Draftnote 接入不影响正式文档阅读与搜索。

### 人工词典与文档链接

通过右上角独立的“关键字词典”入口新增词条、别名并启用，词典管理不放在设置页内。初始词典为空，
程序只扫描正式文档目录，不从文件名生成词条，不收录 Draftnote 临时笔记。
词条和别名共享不区分大小写的唯一约束；重叠词语优先匹配较长的已知词条。

“批量导入关键词”只接受粘贴多行文本，每行一个词；空行忽略、两端空白去除。
先预览新增、重复、别名冲突和无效行，再确认导入。新词默认启用并自动匹配，
已有词条跳过，不覆盖其别名、启用状态或人工绑定；别名和绑定关系仍逐条手工修改。
若有别名冲突或无效行，需修正后再提交；确认时会重新校验，并在单个事务中导入，失败不留下部分词条。

- 自动匹配：按词条及别名匹配标题或文件名，忽略两端空白及数字前缀（数字后可无空格）。
  词条后接标点、符号及括注也能命中，例如“001桂枝”“桂枝（《本经》）”可匹配人工词条“桂枝”；
  “桂枝汤”这类直接相连的文字后缀不属于“桂枝”的同名目标。原标题及路径保留，不自动创建词条。
- 仅手动绑定：只使用勾选的文档，不合并自动结果。文档消失后保留并标记绑定，
  不会自动改绑到其他同名文件。可取消缺失项并选择正确文档修复。
- 文档目录默认每 60 秒刷新一次，Docker 下沿用 `INDEX_INTERVAL`；非 Docker 可设置
  `-catalog-interval`。也可在管理页立即重新扫描。扫描不覆盖人工词条或关联。
- 内链仅改变正式文档阅读/预览的渲染结果，不修改源文件。跳过既有链接、代码、脚本、
  样式及数学区域，并保留内联排版。只有当前文档自身的目标不生成自链接。
- 多目标在当前词语旁选择；Escape 或点击外部关闭。预览中的目标另开标签页，
  不替换当前预览。词典修改后，新渲染立即生效；已经打开的页面需要刷新。

词典使用 SQLite 作为唯一持久化来源，匹配使用内存快照，不逐词访问数据库。
全文搜索仍由 Recoll 负责；备份时停止服务后备份整个数据根目录，不直接覆盖运行中的数据库。
数据库带有应用标识及模式版本，遇到未知数据库或不支持的版本会拒绝接管，不会重置数据。
纯 Joplin 模式未明确提供 `-topdir` 时不建立文件词典，避免扫描临时目录。

容器端到端验收（需要宿主机 Python 3 和 Docker，在隔离临时目录中运行）：

```sh
python3 scripts/docker-e2e.py
```

浏览器交互验收使用 `scripts/browser-e2e.py`，需要 Selenium、Chromium 和匹配的
ChromeDriver。通过 `BASE_URL` 指向已加载文档的测试环境；可用 `SCREENSHOT_DIR`
保存桌面及窄屏截图。它会检查目录状态、日期输入和高亮预览的新标签页行为，不修改文档。
Draftnote 的 HTTP 测试使用临时认证 Git 服务和 Rust 生成的固定加密样本；
设置 `DRAFTNOTE_BROWSER_SCRIPT` 指向 `scripts/draftnote-browser-e2e.py` 可额外运行浏览器交互验收，
不会连接真实仓库。
`LEXICON_BROWSER_SCRIPT` 可指向 `scripts/lexicon-browser-e2e.py`，在词典 HTTP 测试的隔离数据上
验证编辑、别名冲突、多目标选单及预览新标签行为，不向真实词典写入测试词条。

## 依赖

- **Go** >= 1.23（仅编译时需要）。
- **Recoll** 已安装且在 `PATH` 中（提供 `recollindex` 和 `recollq`）。
  Debian/Ubuntu：`sudo apt install recoll`。

## 配置 Go 工具链

只有编译二进制时需要 Go；部署后的二进制是自包含的，运行时不需要 Go。

### 安装 Go

从 <https://go.dev/dl/> 下载 **Go 1.23 或更高版本** 并安装。Linux 上（按需调整
版本/架构）：

```sh
curl -fsSL -o go.tgz https://go.dev/dl/go1.23.4.linux-amd64.tar.gz
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf go.tgz
export PATH=$PATH:/usr/local/go/bin
go version   # -> go version go1.23.4 ...
```

arm64 主机用 `go1.23.4.linux-arm64.tar.gz`。macOS/Windows 用下载页对应的安装包。
若无法全局安装，可把压缩包解压到任意目录，并设置 `GOROOT`/`PATH` 指向它，例如：

```sh
tar -C "$HOME" -xzf go.tgz && mv "$HOME/go" "$HOME/goroot"
export GOROOT=$HOME/goroot
export PATH=$GOROOT/bin:$PATH
export GOPATH=$HOME/gopath      # 模块/构建缓存；任意可写目录
```

### 工具链说明

- 本项目在 `go.mod` 中锁定 `go 1.23.4`，依赖也锁定为可用 Go 1.23 编译的版本
  （`goldmark v1.7.8`、`golang.org/x/net v0.38.0`、`modernc.org/sqlite v1.34.1`
  ——纯 Go 的 SQLite 驱动，无 CGO，用于 Joplin 模式）。
- 如果你安装的正好是 1.23.x，想阻止 Go 自动下载更新的工具链，设置
  `GOTOOLCHAIN=local`：

  ```sh
  export GOTOOLCHAIN=local
  ```

- 首次编译会下载两个模块依赖。若要完全离线编译，先在联网时运行一次
  `go mod download`，或用 `go mod vendor` 内置依赖后以
  `go build -mod=vendor ./...` 编译。

## 编译

```sh
git clone <本仓库> go_recoll_webui
cd go_recoll_webui
go build -o go_recoll_webui ./cmd/go_recoll_webui
```

生成一个单独的静态二进制 `go_recoll_webui`。

运行单元测试：

```sh
go test ./...
```

运行端到端验收测试（自动构建二进制、在文件模式和 Joplin 模式下索引一份临时语料、
启动服务，并断言所有用户可见功能——搜索、分页、预览高亮、导出、目录浏览、TOC、
设置、Joplin 笔记，外加安全抽查）。需要 `recollindex`、`recollq`、`python3`、`curl`
在 `PATH` 中；所有状态创建在临时目录并在退出时清除：

```sh
scripts/e2e.sh
```

首个断言失败即以非零码退出，适合接入 CI。若 recoll 的 Python 绑定或 `rcljoplin.py`
未安装，Joplin 模式的检查会优雅跳过。

## 用 Recoll 建立索引

`go_recoll_webui` 只查询已有的 Recoll 索引，本身不建索引。先让 Recoll 指向你的
wiki 目录并建一次索引：

```sh
# 使用独立的配置目录，避免影响你个人的 Recoll 配置。
export RECOLL_CONFDIR=~/.recoll-wiki
mkdir -p "$RECOLL_CONFDIR"
echo 'topdirs = /path/to/your/wiki' > "$RECOLL_CONFDIR/recoll.conf"

recollindex          # 建立索引
```

文件变化后重新运行 `recollindex`（或使用 Recoll 的实时监控模式，详见 Recoll 手册）。

## 运行

```sh
RECOLL_CONFDIR=~/.recoll-wiki \
  ./go_recoll_webui -topdir /path/to/your/wiki -addr 127.0.0.1:8080
```

然后打开 <http://127.0.0.1:8080>。

### 命令行参数

| 参数        | 默认值             | 说明                                              |
|-------------|--------------------|---------------------------------------------------|
| `-topdir`   | *（必填\*）*       | wiki 根目录，仅提供其下的文件。                     |
| `-addr`     | `127.0.0.1:8080`   | 监听地址。                                          |
| `-confdir`  | *（空）*           | Recoll 配置目录。空 = `$RECOLL_CONFDIR` 或 `~/.recoll`。 |
| `-perpage`  | `25`               | 每页默认搜索结果数。                                |
| `-recollq`  | `recollq`          | `recollq` 二进制的路径。                            |
| `-joplindb` | *（空）*           | Joplin SQLite 数据库路径；启用 Joplin 模式（见下）。 |

\* 除非提供 `-joplindb`，否则 `-topdir` 必填。它必须和你用 Recoll 索引的
`topdirs` 一致，这样 `recollq` 返回的 `file://` URL 才能解析到 `-topdir` 下的文件。

## Joplin 模式（直接从 Joplin 数据库提供笔记）

如果你的内容存在 Joplin 的 SQLite 数据库里，而不是导出的文件，
`go_recoll_webui` 可以直接从数据库读笔记正文——不需要每次改动都导出 Markdown/HTML。

工作方式：

- **搜索**由 Recoll 提供，用 Recoll 自带的 Joplin 索引器 `rcljoplin.py`（在 recoll
  源码的 filters 目录）建索引。这一步用 Python。
- **展示**是纯 Go：当搜索结果是 `joplin://` URL 时，程序直接从 SQLite 读那条
  笔记的 Markdown 正文，用 goldmark 渲染后提供。笔记本浏览（`/jbrowse`）和笔记
  预览高亮（`/jpreview`）也直接读数据库。

### 1. 用 Recoll 索引 Joplin 数据库

Recoll 通过 `rcljoplin.py` 索引 Joplin 数据库。指向你的数据库（它从
`recoll.conf` 读 `joplindbpath`，默认是 `~/.config/joplin-desktop/database.sqlite`）：

```sh
export RECOLL_CONFDIR=~/.recoll-joplin
mkdir -p "$RECOLL_CONFDIR"
cat > "$RECOLL_CONFDIR/recoll.conf" <<EOF
topdirs =
joplindbpath = /path/to/joplin/database.sqlite
EOF

# 运行 recoll 的 Joplin 索引器。部分 recoll 发行包有个 bug：
# recoll/rclconfig.py 里的裸 "import conftree" 会失败；下面的 wrapper 在运行时
# 修复它，不改任何系统文件。
python3 scripts/rcljoplin_run.py \
  /usr/share/recoll/filters/rcljoplin.py index -c "$RECOLL_CONFDIR"
```

（如果你的 recoll 打包正确，可以直接运行 `rcljoplin.py`，wrapper 此时是空操作。
笔记变化后重新运行即可——recoll 按笔记更新时间增量索引。）

### 2. 以 Joplin 模式运行

```sh
RECOLL_CONFDIR=~/.recoll-joplin \
  ./go_recoll_webui \
    -joplindb /path/to/joplin/database.sqlite \
    -confdir ~/.recoll-joplin \
    -addr 127.0.0.1:8080
```

数据库以**只读**方式打开（`mode=ro&immutable=1`），服务器绝不写你的 Joplin 数据。
（只读打开用的是 SQLite `file:` URI，无法表示含 `?` 或 `#` 的路径；这类数据库路径
会被明确报错拒绝——请把数据库移到不含这些字符的路径。）
文件模式（`-topdir`）和 Joplin 模式可以同时启用，两种来源的结果都能正确渲染。

## 部署

### systemd（Linux）

创建 `/etc/systemd/system/go-recoll-webui.service`：

```ini
[Unit]
Description=go_recoll_webui
After=network.target

[Service]
Type=simple
User=www-data
Environment=RECOLL_CONFDIR=/var/lib/recoll-wiki
ExecStart=/usr/local/bin/go_recoll_webui -topdir /srv/wiki -addr 127.0.0.1:8080
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

```sh
sudo cp go_recoll_webui /usr/local/bin/
sudo systemctl daemon-reload
sudo systemctl enable --now go-recoll-webui
```

用 cron 或 systemd timer 定时运行 `recollindex`（使用相同的 `RECOLL_CONFDIR`）
来刷新索引。

### 反向代理（TLS）

本应用按设计只监听明文 HTTP。请用 nginx/Caddy 在前面做 TLS 终止。nginx 示例：

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

## 安全说明

- 已阻止路径穿越：`/view`、`/preview`、`/download` 会拒绝任何解析到 `-topdir`
  之外的路径。
- 应用本身无鉴权。若对外暴露，请置于带访问控制的反向代理之后。

## 有意未实现的功能

相比上游 Python 版 recoll-webui，以下功能未实现，因为它们依赖 Recoll 的 Python
API，或不适用于单索引、纯本地的 Markdown/HTML wiki：

- 词干感知的高亮（本项目的预览高亮是纯子串匹配）。
- PDF 按页锚点打开。
- 多索引 / 额外配置目录。
- 永久链接（基于 rcludi 的稳定链接）。
- 同义词文件。

## 许可证

采用 **GNU 通用公共许可证 v3.0 或更高版本**（GPL-3.0-or-later）授权，见
[LICENSE](LICENSE)。本项目依赖的 Recoll 采用 GPL-2.0-or-later，与以 GPLv3 分发
本项目兼容。
