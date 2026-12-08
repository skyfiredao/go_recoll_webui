# go_recoll_webui

[English](README.md) | **中文**

用于搜索和浏览 **Markdown**、**HTML** 文档的 Go Web 界面，接入
[Recoll](https://www.recoll.org) 全文索引、Git Draftnote 笔记和人工关键字词典。
搜索使用 `recollq`，正文使用 [goldmark](https://github.com/yuin/goldmark) 渲染，
前端资源嵌入二进制。

## 功能

- **全文搜索**：通过 `recollq` 搜索 Markdown 和 HTML 文件。
- **排序**：按相关度、日期、路径、文件名、大小、作者排序；非相关度排序支持升序/降序。
- **目录过滤**：将搜索限定在某个子目录。
- **日期范围过滤**（起始 / 结束）。
- **结果预览**：独立的新标签阅读页，保留正文排版和页内目录；命中导航浮动在文章容器右上角，位置条沿文章右侧显示匹配分布，均随文章宽度对齐，点击标记定位命中。不带侧栏、全局搜索或跳离预览的应用导航。
- **页面渲染**：Markdown 使用 goldmark，支持 GFM 表格和删除线；
  HTML 优先提取 `#rendered-md`，没有该节点时提取 body。
  阅读页和预览页支持 Mermaid 图表及 JSON、Shell 代码高亮。
- **Wiki 浏览**：目录树记住当前标签页的展开状态和滚动位置，高亮正在阅读的文件；
  根目录、上级目录和路径导航只定位左侧目录，不替换正在阅读的正文。
  旧 `/browse` 地址返回主界面并定位目录。顶部图标按钮将侧栏收缩为可见的 36px 窄条，
  状态保存在当前标签页；窄屏默认收缩。支持页内目录（TOC）及窄屏阅读布局。
- **统一搜索栏**：阅读和浏览页面均可搜索；日期范围支持日历选择及键盘输入。
- **人工词典内链**：SQLite 保存人工词条、别名和手动关联；文档扫描不生成词条。正文匹配唯一文档时直接链接，多目标时在原文处弹出包含标题及完整路径的选单。
- **下载**原始文件。
- **CSV / JSON API**：`GET /json` 返回 `query` 对象和 `results` 数组，
  `GET /csv` 返回表头行加数据行。两者都接受与
  `/search` 相同的查询参数（`q`、`dir`、`sort`、`desc`、`after`、`before`）。
  导出的摘要仍为 Recoll 片段，不是界面的正文摘要。
- **结果列表**：第一行是序号和标题；第二行是渲染后正文前 100 个 Unicode 字符，
  不高亮，单行显示；第三行是所在目录和“高亮预览”，超宽文字省略显示。
  不显示作者、日期或 MIME 类型，保留折叠的重复文档数。
  正文不可用或结果为内嵌文档时，正文摘要为空。
  仅在配置有效 HTTP/HTTPS 路径映射时显示“外部打开”，不再提供失效的本地文件链接。
- **路径重写（mounts）**：把本地 `file://` 路径映射成可浏览的 URL（如
  `https://server/docs`）用于“打开”链接，可在设置页按每个 top 目录配置，或通过
  `recoll.conf` 的 `webui_mount_*` 配置。
- **点击标题动作可配**：阅读 / 高亮预览 / 下载 / 外部打开（无有效 mount URL 时回退到阅读）。
- **设置页**（Cookie 持久化）：每页结果数、最大结果数、文件夹下拉层数、
  默认排序/顺序、词干开关、折叠重复、CSV 时间格式与字段、点击标题动作和 mounts。
  保留的摘要上下文/字符数控件不改变界面的固定 100 字摘要，也不控制 Recoll CLI 片段。
- **管理员选项**（从 `recoll.conf` 读取）：`webui_maxperpage`（每页上限）、
  `webui_defaultsort`、`webui_nojsoncsv`（禁用 CSV/JSON 接口）、
  `webui_nosettings`（隐藏设置页）、`noresultlinks`（隐藏结果操作链接）、
  `shortenpaths`（缩短目录标签）、`logquery`（记录每次查询）。
  `webui_nosettings` 同时禁用词典和 Draftnote 写操作，以及文档转移、删除。
- **OpenSearch** 描述文件（`/osd.xml`），支持浏览器地址栏搜索。
- **Joplin 模式**：直接从 Joplin SQLite 数据库（只读）提供笔记正文，无需导出文件。
- **Draftnote 笔记区**：支持 PIN 解密、编辑、标签、删除、历史版本及解密后的正文对比。
  笔记发布后才进入正式文档搜索。
- **文档操作**：正式文档复制到 Draftnote，笔记发布为 Markdown/HTML，
  明确确认后覆盖已有文档，以及独立删除正式文档。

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

| 路径 | 内容 |
|--------|------|
| `documents/` | 正式文档，唯一的浏览和索引根目录 |
| `recoll/` | 自动生成的 Recoll 配置、索引和索引状态 |
| `config/` | 服务端接入配置；`draftnote.json` 包含 Git 凭证与 PIN，文件权限为 0600 |
| `draftnote/` | 独立 Git 缓存及临时正文对比文件，不参与 Recoll 索引 |
| `wiki.db` | 人工词典、文档元数据和关联关系，权限 0600，不保存文档正文 |
| `transfers.db` / `transfers.lock` | 复制、发布、删除操作的持久化日志及写锁 |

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
不要把 Draftnote 缓存、配置或未发布内容放进 `documents/`。备份的数据根目录包含接入凭证，需限制备份访问权限。

### Draftnote 接入

左侧显示正式文档树；配置仓库地址后显示独立的 Draftnote 树，同步失败仍保留入口。
Draftnote 使用普通目录样式，展开后按 App 的原始 tag 显示子目录，
包括全部笔记、未分类、各标签和只读回收站；多标签笔记出现在各自分类下。
展开目录不切换右侧页面，选择笔记后才显示相应内容。
文章切换只更新右侧内容，左侧目录节点、展开状态和滚动位置保留；地址栏及前进后退同步更新。
进入“设置 → Draftnote 接入”，填写 HTTP/HTTPS Git 地址、分支（默认 `draftnote`）、
用户名、Token/密码，以及加密笔记所需的 6 位 PIN，点击“保存并连接”。
后续通过笔记区的“立即同步”手动获取远端更新。
Token/PIN 不回填、不存入 Cookie；留空保留原值，勾选清除才会删除保存值。
搜索与阅读偏好仍独立保存在当前浏览器。

临时笔记区支持旧版明文字符串、明文分段数组和 `aes-gcm-siv-v1` 加密分段。
错误 PIN、损坏数据和未知版本会明确显示错误，不把密文作为正文。
历史页沿用 App 的版本列表和差异面板，选择版本即与其上一版比较，首版与空正文比较；
新增行绿色、删除行红色，保留变化附近三行上下文。历史版本若使用不同 PIN，
需要在设置中提供对应 PIN。Git 仓库改名或切换分支后使用独立缓存。

当前且可解密的非回收站笔记提供“编辑笔记”，支持 CodeMirror 正文编辑、标签修改、
Markdown/Mermaid 框图预览和代码高亮。标签沿用 App 的标签块输入，Enter、逗号、Tab 或失焦提交，
空输入时退格删除最后一个标签，也可点击标签上的 ×。框图保留 Mermaid 原生样式与 HTML 标签布局，
在禁用脚本和外部资源的隔离框中显示。点击“保存并推送 Git”（或 Ctrl/Cmd+S）会直接
提交并推送配置的分支，只有远端确认后才标记成功。现有 JSON 中未编辑的字段保持不变。
远端同一笔记变化会显示冲突，不强推；失败时保留编辑内容，离开页面前提示未保存。
正文不存入浏览器 localStorage/sessionStorage，关闭后不保证保留未保存编辑。
当前笔记支持在阅读页修改标签，以及从配置的 Git 分支删除。
历史版本与回收站只读，尚无空白笔记新建、置顶或历史恢复界面。
编辑器和图表资源随应用本地提供，不使用 CDN；Docker 构建包含前端资源构建阶段。

非 Docker 运行时，通过 `-data-dir` 指定应用数据根目录，并安装 Git；
`-topdir` 应仅指向该根目录的 `documents/`，不能指向整个数据根目录。
未启用或初始化失败的 Draftnote 接入不影响正式文档阅读与搜索。

### 复制、发布与删除

- **复制到 Draftnote**：从正式 Markdown/HTML 文件创建新的 Git 笔记，保留源文件。
  HTML 转换为 Markdown，不支持的排版和嵌入内容会显示转换警告。
  本地链接改写为 Wiki 路由，不复制附件。
- **发布正式文档**：将当前可解密笔记写入文档根目录下的相对 `.md` 或 `.html` 路径。
  已有目标需明确勾选覆盖；预览后再次检查源笔记和目标文件版本。
- 发布后刷新文档目录和 Recoll 索引；只有文件与索引确认成功后，才执行可选的原笔记删除。
  索引或 Git 清理尚未完成时，可重试同一操作。
- **删除正式文档**：删除文件并更新目录和搜索索引，保留 Draftnote 笔记，
  不要求配置 Git 接入。目标变化或重新出现时报告冲突。

这些操作需要可写的 `-data-dir` 和明确指定的 `-topdir`；`webui_nosettings` 会禁用操作。
正式文档没有直接编辑器，修改时使用复制、编辑、发布流程。

### 人工词典与文档链接

通过右上角“关键字词典”入口新增词条、别名并启用。初始词典为空，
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

词典保存在 SQLite 中，匹配使用内存快照。
数据库带有应用标识及模式版本，遇到未知数据库或不支持的版本会拒绝接管，不会重置数据。
纯 Joplin 模式未明确提供 `-topdir` 时不建立文件词典，避免扫描临时目录。

## 依赖

- **Docker 部署**：宿主机安装 Docker 和 Compose。
- **源码编译**：Go **1.27.3 或更高版本**、Node.js **26.13.0** 和 npm **12.2.1**，
  后两项采用 Docker 构建版本。Go 安装包见 [go.dev](https://go.dev/dl/)。
- **非 Docker 运行**：搜索需要 `recollq`；Draftnote 接入需要 Git；
  文件索引、发布及删除需要 `recollindex`。Joplin 索引还需要 Python 3、Recoll Python 绑定和 `rcljoplin.py`。
  使用 `scripts/recoll-index.py` 定时刷新并共享索引锁需要 Python 3，Go 服务本身不需要。

[go.mod](go.mod) 锁定 goldmark v2.1.9、`golang.org/x/net` v0.62.0 和
`modernc.org/sqlite` v1.61.0。SQLite 为纯 Go 实现，用于 Joplin 和应用数据库。
运行二进制时不需要 Go 或 Node.js。离线编译需事先缓存 Go 模块和 npm 包。

## 编译

从本仓库的 `go_recoll_webui/` 目录执行：

```sh
cd web/draftnote
npm ci --ignore-scripts --no-audit --no-fund
npm run build
cd ../..
CGO_ENABLED=0 go build -o go_recoll_webui ./cmd/go_recoll_webui
```

先构建前端，再编译 Go，确保静态二进制包含当前前端资源。

运行单元测试：

```sh
go test ./...
```

容器验收测试会构建镜像，使用隔离的临时数据；需要 Python 3 和 Docker：

```sh
python3 scripts/docker-e2e.py
```

浏览器测试需要 Selenium、Chromium 和匹配的 ChromeDriver。
`scripts/browser-e2e.py` 通过 `BASE_URL` 指向测试环境，可设置 `SCREENSHOT_DIR` 保存截图，
检查导航、搜索布局、日期和高亮预览，不写入文档。
Go HTTP 测试使用隔离的 Git 和词典样本。设置以下环境变量后运行 Go 测试，可启用对应浏览器检查：

| 环境变量 | 脚本 |
|----------|------|
| `SEARCH_LAYOUT_BROWSER_SCRIPT` | `scripts/browser-e2e.py` |
| `DRAFTNOTE_BROWSER_SCRIPT` | `scripts/draftnote-browser-e2e.py` |
| `DRAFTNOTE_WORKSPACE_BROWSER_SCRIPT` | `scripts/draftnote-workspace-browser-e2e.py` |
| `DRAFTNOTE_EDITOR_UI_BROWSER_SCRIPT` | `web/draftnote/test/editor_workspace_browser.py` |
| `TRANSFER_WORKSPACE_BROWSER_SCRIPT` | `web/draftnote/test/transfer_workspace_browser.py` |
| `LEXICON_BROWSER_SCRIPT` | `scripts/lexicon-browser-e2e.py` |
| `LEXICON_IMPORT_BROWSER_SCRIPT` | `scripts/lexicon-import-browser-e2e.py` |

## 用 Recoll 建立索引

非 Docker 部署需先建立独立 Recoll 索引；Docker 在启动时自动处理。
Go 搜索处理器查询已有索引，发布、删除操作还会调用 `recollindex` 更新索引。

```sh
export DATA_DIR="$HOME/workspace/data"
export RECOLL_CONFDIR="$DATA_DIR/recoll"
mkdir -p "$DATA_DIR/documents"
mkdir -p "$RECOLL_CONFDIR"
printf 'topdirs = %s\n' "$DATA_DIR/documents" > "$RECOLL_CONFDIR/recoll.conf"
recollindex -c "$RECOLL_CONFDIR"
```

建索引前将文档放入 `$DATA_DIR/documents/`。非 Docker 部署的外部文件变化需要刷新索引；
定时刷新与发布并用时，使用 `scripts/recoll-index.py` 和同一配置目录共享索引锁。
`-catalog-interval` 只刷新词典文档元数据，不刷新全文索引。

## 运行

```sh
./go_recoll_webui -data-dir "$DATA_DIR" -topdir "$DATA_DIR/documents" \
  -confdir "$RECOLL_CONFDIR" -addr 127.0.0.1:8080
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
| `-data-dir` | *（空）* | 可写的应用数据根目录，保存配置、词典、Git 缓存和操作日志；留空禁用这些集成。 |
| `-catalog-interval` | `1m` | 正式文档元数据刷新周期，使用正数 Go 时长，如 `30s`；不定时执行 Recoll 索引。 |

\* 除非提供 `-joplindb`，否则 `-topdir` 必填。它必须和你用 Recoll 索引的
`topdirs` 一致，这样 `recollq` 返回的 `file://` URL 才能解析到 `-topdir` 下的文件。
应用数据根目录必须位于正式文档树之外。发布、删除更新索引需要明确提供 `-confdir`，
即使搜索已使用 `RECOLL_CONFDIR`。

## Joplin 模式（直接从 Joplin 数据库提供笔记）

Joplin 模式直接从 SQLite 数据库读取 Markdown 笔记正文。
自带 Compose 服务运行文件模式；Joplin 需独立部署，并提供下述 Python 绑定和过滤器。

- **搜索**由 Recoll 提供，用 Recoll 自带的 Joplin 索引器 `rcljoplin.py`（在 recoll
  源码的 filters 目录）建索引。这一步用 Python。
- **展示**是纯 Go：当搜索结果是 `joplin://` URL 时，程序直接从 SQLite 读那条
  笔记的 Markdown 正文，用 goldmark 渲染后提供。笔记本浏览（`/jbrowse`）和笔记
  预览高亮（`/jpreview`）也直接读数据库。

### 1. 用 Recoll 索引 Joplin 数据库

将 Joplin 导出或备份数据库放在 `$DATA_DIR/joplin.sqlite`。
Recoll 从 `joplindbpath` 读取数据库路径：

```sh
export RECOLL_CONFDIR="$DATA_DIR/recoll-joplin"
mkdir -p "$RECOLL_CONFDIR"
cat > "$RECOLL_CONFDIR/recoll.conf" <<EOF
topdirs =
joplindbpath = $DATA_DIR/joplin.sqlite
EOF

python3 scripts/rcljoplin_run.py \
  /usr/share/recoll/filters/rcljoplin.py -c "$RECOLL_CONFDIR" index
```

按 Recoll 安装位置调整过滤器路径。包装脚本处理部分发行包的 `conftree` 导入问题，
笔记变化后重新运行索引。

### 2. 以 Joplin 模式运行

```sh
./go_recoll_webui -joplindb "$DATA_DIR/joplin.sqlite" \
  -confdir "$RECOLL_CONFDIR" -addr 127.0.0.1:8080
```

数据库以**只读**方式打开（`mode=ro&immutable=1`），应使用快照，
不要直接读取正在被 Joplin 修改的数据库。本实现拒绝路径中的 `?` 或 `#`。
文件模式（`-topdir`）和 Joplin 模式可以同时启用；未明确提供 `-topdir` 时禁用文件词典。

## 部署

### systemd（Linux）

使用独立服务账号运行二进制，提供 `-topdir`、`-confdir` 和 `-data-dir`。
该账号需要读取文档、写入数据根目录；发布和删除还需要文档目录写权限。
通过 cron 或 systemd timer 定时调用 `scripts/recoll-index.py -c`，
使用与服务一致的配置目录共享索引锁。

### 反向代理（TLS）

使用 nginx、Caddy 等反向代理提供 TLS 和访问控制。
保留请求的 Host 头及非默认端口，使写操作的同源校验与浏览器 Origin 一致。

## 安全说明

- 已阻止路径穿越：`/view`、`/preview`、`/download` 会拒绝任何解析到 `-topdir`
  之外的路径。
- 应用使用明文 HTTP，没有登录鉴权；Compose 默认绑定宿主机回环地址。
  对外访问需在代理提供访问控制和 TLS，覆盖设置页和所有写接口。
- Markdown 渲染忽略原始 HTML；导入 HTML 的正文直接嵌入阅读页，只应使用可信文档。
  Mermaid 隔离框不负责净化整篇导入 HTML。

## 限制

预览高亮采用不区分大小写的子串匹配，不使用词干扩展。
尚无 PDF 按页打开、多索引查询、rcludi 永久链接界面或同义词文件管理。

## 许可证

采用 **GNU 通用公共许可证 v3.0 或更高版本**（GPL-3.0-or-later）授权，
见 [LICENSE](LICENSE)。
