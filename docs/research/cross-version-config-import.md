# 跨版本配置导入可行性与技术调研报告

> 调研目标：评估本工具（`MCModsConfigsBackup`）是否可用于 Minecraft 跨版本配置导入以减少用户手动重配工作，重点聚焦“**只导入源版本与目标版本共同存在的模组**”时的技术边界、现有代码缺陷与演进方案。

---

## 1. 核心结论

**结论：可行（架构基础已具备约 70%），但当前代码直接用于“跨 MC 版本导入”存在关键路径缺陷、配置兼容性盲区与体验断点，不能无脑覆盖，需要补齐边界保护与“跨版本直接导入”工作流。**

- **已具备的核心能力**：项目当前通过 `backup_manifest.json` 记录 `mod_id`、`version`、`src_rel`，并在 `PrepareRestore` 中**已实现按 `mod_id` 对“源备份”与“目标版本已安装模组”求交集**，自动跳过目标版本未安装的模组（`skipped_mods`），并将版本号不一致的共同模组归入人工复核列表（`mismatched_mods`）。
- **核心边界**：
  1. **可以显著减少手动改设置**：对于绝大多数纯配置文本文件（JSON / TOML / Properties / `.txt`），尤其是跨小版本（如 `1.20.1 → 1.20.4`）或同加载器升级（如 `1.21.1 → 1.21.4` Fabric），导入共同模组的配置可省去 70%~90% 的重复配置工作。
  2. **无法 100% 无损替代手动调整**：跨大版本（如 `1.20.1 → 1.21.4`）或跨加载器（Fabric ↔ NeoForge/Forge）时，模组 ID 变更、配置 Schema 重构（如 Sodium 0.5→0.6）、`options.txt` 按键未纳入备份、以及大体积缓存/数据库目录（DH/Voxy/Xaero）不兼容，都会导致配置被重置、失效甚至启动崩溃。
  3. **当前实现存在一个高危 Bug**：若目标版本是刚装好模组、**尚未启动过游戏**的新版本（`versions/<目标>/config` 目录尚未生成），`CommitRestore` 会误判为“非版本隔离”，把配置错误写到 `.minecraft/config` 根目录——这恰好命中跨版本迁移最常见的使用场景。

---

## 2. 现有代码能力矩阵

| 能力维度 | 当前状态 | 代码位置 | 实际行为与跨版本局限 |
| :--- | :--- | :--- | :--- |
| **扫描多版本目录** | ✅ 已支持 | `internal/scanner/scanner.go:55-75` | 扫描 `<mcPath>/versions/*` 子目录 |
| **解析 Mod 元数据** | ⚠️ 部分支持 | `internal/scanner/scanner.go:132-295` | 支持 `fabric.mod.json`、`META-INF/mods.toml`、`META-INF/neoforge.mods.toml`、`mcmod.info`；但 **TOML 仅正则匹配首个 `modId`**，且**未解析 Jar-in-Jar 嵌套模组** |
| **配置文件启发式匹配** | ⚠️ 部分支持 | `internal/scanner/scanner.go:321-366, 465-514` | 按 `modID`/`modName` 前缀匹配 `config/` 顶层项 + 硬编码 Litematica/Xaero/Voxy/DH 特殊目录；**未覆盖 `options.txt`（按键绑定）、`defaultconfigs/`、`serverconfig/`** |
| **清单记录元数据** | ✅ 已支持 | `internal/backup/backup.go:25-31, 290-295` | 写入 `backup_manifest.json`（含 `mod_id`、`mod_name`、`version`、`src_rel`） |
| **仅导入共同存在模组** | ✅ 已支持（经由 ZIP） | `internal/backup/backup.go:407-444` | `PrepareRestore` 扫描目标版本 `targetScan.Mods`，以 `item.ModID` 查表：未安装 → `skipped_mods`（自动跳过）；版本一致 → `ready_files`；版本不同 → `mismatched_mods` |
| **跨版本复核界面** | ⚠️ 有体验/逻辑瑕疵 | `frontend/src/components/RestoreReviewModal.vue:25-63, 111-156` | 展示 3 类统计与勾选列表；但 **`mismatched_mods` 默认全选**，且以 `src_rel` 为 key 导致共享目录（如 Xaero 双模组）互相联动冲突 |
| **写入目标版本目录** | ❌ **存在跨版本高危 Bug** | `internal/backup/backup.go:468-470, 513-525` | 通过 `os.Stat(versions/<ver>/config)` 判断是否隔离。**新版本未首次启动时无 `config/` 目录，会错误写回 `.minecraft/config` 根目录** |
| **跨版本直接导入（免 ZIP）** | ❌ 未实现 | `frontend/src/views/WorkbenchView.vue:473-498`, `app.go:111-147` | 目前必须“选旧版本→扫描→打包 ZIP→切新版本→选 ZIP→还原”，无“源版本 → 目标版本”直连导入 |
| **覆盖前安全备份/回滚** | ❌ 未实现 | `internal/backup/backup.go:542-556` | `os.Create(fullDest)` 直接截断覆写，无导入前自动快照或一键回滚机制 |

---

## 3. 深度分析：“只导入共同存在的模组”的技术边界与代码缺陷

### 3.1 新版本未启动导致“隔离路径逃逸”Bug（高危）

- **代码位置**：`internal/backup/backup.go:469-470` 与 `513-525`、`internal/scanner/scanner.go:402-409`。
- **现象**：用户在启动器（PCL2 / HMCL / Prism）中新建了开启版本隔离的 `1.21.4-Fabric`，放好 `versions/1.21.4-Fabric/mods/*.jar` 后，打算先导配置再进游戏。由于尚未进过游戏，`versions/1.21.4-Fabric/config` 尚不存在，`hasIsolatedConfig` 判定为 `false`，所有配置会被写进全局 `.minecraft/config/`，进入游戏后配置完全不生效。
- 同样的问题也出现在 `backup.go:521` 对 `../schematics`、`../XaeroWaypoints` 等目录的判断中。
- **修复方向**：判断是否隔离应优先检查 `versions/<target>/mods` 是否存在（或显式提供“强制写入版本隔离目录”开关），若目标版本启用了隔离则主动 `os.MkdirAll(filepath.Join(versionDir, "config"), 0o755)`。

### 3.2 Jar-in-Jar（嵌套 JAR）与多 Mod JAR 漏识别

- **Fabric 规范**：`fabric.mod.json` 根级 `jars` 数组（如 `META-INF/jars/*.jar`）用于内嵌依赖模组或子模组，Fabric Loader 运行时会自动解包加载。
- **NeoForge / Forge 规范**：通过 `META-INF/jarjar/metadata.json` 声明内嵌 JAR；同时 `META-INF/neoforge.mods.toml` / `mods.toml` 允许包含多个 `[[mods]]` 区块。
- **当前代码缺陷**：
  - `scanner.go:151-189` 未读取 `fabric.mod.json` 中的 `jars` 字段，也未递归解析 `META-INF/jarjar/metadata.json`。若某库/子模组在旧版独立安装、在新版被其他模组 JiJ 内嵌（或反之），交集比对会漏掉它。
  - `scanner.go:193-203` 对 TOML 使用 `reTomlModID.FindStringSubmatch` 仅匹配全文第一个 `modId`，无法处理多 `[[mods]]` 区块，且若文件顶部注释或前置块出现 `modId=` 会误提取。

### 3.3 跨加载器 / 跨大版本的 Mod ID 变更

- 典型案例：
  - 渲染优化：`sodium` (Fabric/NeoForge 1.21+) ↔ `embeddium` / `rubidium` (Forge 1.20.1)
  - 光影加载：`iris` (Fabric/NeoForge 1.21+) ↔ `oculus` (Forge 1.20.1)
  - 地图模组：`xaerominimap` ↔ `xaerominimapfair`（公平版）
  - 物品管理器：`jei` / `rei` (`roughlyenoughitems`) / `emi`
- 严格按 `mod_id` 精确匹配时，这些会被视为“不同模组”而跳过——**这是安全且符合预期的**（因为它们的配置格式往往也不兼容，如 `sodium-options.json` vs `embeddium-options.json`）；但可在 UI 上对 `xaerominimap` ↔ `xaerominimapfair` 这类确认兼容的变体提供可选的**别名映射表（Alias Map）**。

### 3.4 共享配置文件/目录的归属冲突

- **代码位置**：`scanner.go:505-507`、`backup.go:421-444`、`RestoreReviewModal.vue:28-54`。
- **现象**：`xaerominimap` 和 `xaeroworldmap` 会同时匹配 `../XaeroWaypoints`、`../XaeroWorldMap`、`../xaero`。
- **后果**：
  - 在 `RestoreReviewModal.vue:31,136` 中，勾选状态按 `selectedMismatched[m.src_rel]` 存储，两个模组的同名目录共享同一个布尔值。
  - 若一个模组版本一致（进了 `ready_files`）而另一个版本不一致（进了 `mismatched_mods`），用户在弹窗里取消勾选后者，依然会被 `ready_files` 覆盖写入。
- **建议**：在导入预览阶段按 `src_rel` 去重聚合，标明“关联模组列表”，而非拆成冲突的多行。

### 3.5 `options.txt` 与模组按键绑定（用户“手动改设置”的最大痛点）

- 根据 Minecraft 官方规格，`options.txt` 位于版本根目录（与 `config/` 同级），采用 `key:value` 格式，**几乎所有模组的按键绑定都以 `key_<translation_key>:<key_code>` 形式保存在 `options.txt` 中**（例如 `key_key.xaero_new_waypoint:key.keyboard.b`），而不是保存在 `config/` 里。
- 历史格式断层：MC 1.13+ 使用 GLFW 字符串键码（如 `key.keyboard.w`、`key.mouse.left`），而 1.12.2 及更早版本使用 LWJGL 整数键码（如 `17`、`-100`），二者不可直接互导。
- **最佳做法**：绝不整文件覆盖 `options.txt`（避免破坏 `version:<DataVersion>` 与原版视频/材质包设置），而是单独提供“**仅合并 `options.txt` 中的 `key_*` 按键行（同为 1.13+ 时）**”的可选功能。

---

## 4. 跨版本配置文件兼容性与风险分级

在跨 MC 版本场景下，即使两个版本安装了**同一个 `mod_id`**，其版本号几乎必然不同（全部落入 `mismatched_mods`）。不同配置框架与模组对“旧配置导入新版本”的容忍度差异极大：

| 风险等级 | 典型代表 / 配置框架 | 跨版本行为（基于一手规范与生态实践） | 推荐默认策略 |
| :--- | :--- | :--- | :--- |
| **Tier 1：低风险（通常可直接导入）** | • **Cloth Config (AutoConfig)** / **YACL**（基于 Gson JSON）<br>• **Xaero 设置文件**（`xaerominimap.txt`, `xaeroworldmap.txt`）<br>• **Litematica 投影目录**（`../schematics` 仅 `.litematic` 文件） | • Gson 默认**静默忽略多余的旧字段**，缺失的新字段回退到代码默认值；仅在字段**重命名或改类型**时该项重置为默认，极少引发崩溃。<br>• Xaero `.txt` 键值对解析器对未知键容错性高，跨版本兼容性好。 | **默认勾选导入**（仍建议先做目标备份） |
| **Tier 2：中风险（需提示/复核，可能重置或需合并）** | • **NeoForge / Forge `ModConfigSpec` / `ForgeConfigSpec`**（NightConfig `.toml`）<br>• **MaLiLib 生态**（Litematica/Tweakeroo/MiniHUD 配置）<br>• **Sodium**（`sodium-options.json`）<br>• **Distant Horizons**（`DistantHorizons.toml`） | • **NightConfig TOML**：遇到类型不匹配、范围越界或语法/结构冲突时会触发验证修正（`Correcting`）或 `ParsingException`，自动将文件重命名为 `.bak` 并重置为默认。<br>• **Sodium**：0.4→0.5→0.6 间配置结构多次重构，且存在 `sodium-fingerprint.json` 环境校验；跨大版本覆盖旧 `sodium-options.json` 容易被重置或触发启动异常。<br>• **MaLiLib**：同 MC 大版本内稳定，跨大版本（如 1.20→1.21）常有键名增删导致部分快捷键/开关回退默认。<br>• **DH `.toml`**：大版本升级常变更配置 Schema 触发重置。 | **标黄提示“跨版本可能部分重置”**；对 JSON/TOML 未来可做**键级交集保留（Key-level Merge）** |
| **Tier 3：高风险（跨版本默认禁止/需强警告）** | • **`../Distant_Horizons_server_data`**（SQLite + `-wal`/`-shm`）<br>• **`../voxy` / `../.voxy`**（体素 LOD 缓存）<br>• **`../XaeroWaypoints` / `../XaeroWorldMap`**（大体积世界/服务器路径绑定数据）<br>• **遗留/无清单 ZIP**（`legacy: true`） | • DH SQLite 处于 WAL 模式，必须将 `.sqlite`、`-wal`、`-shm` 作为原子整体拷贝，跨版本可能触发耗时迁移或数据库损坏。<br>• Voxy/DH 缓存体积动辄数 GB 且与方块状态/维度高度耦合。<br>• Xaero 路径点目录与服务器 IP/维度哈希强绑定，直接覆盖可能冲掉目标版本已有的新路径点。 | **默认不勾选**（与纯配置严格分离）；勾选时弹二次风险提示，且拷贝前确认游戏未运行 |

---

## 5. 架构改进建议：一等公民级“跨版本直接导入”工作流

### P0（必须修复，否则跨版本不可靠）
1. **新增“跨版本直接导入”入口（免 ZIP 中转）**
   - 后端新增 `PrepareCrossVersionImport(mcPath, sourceVersion, targetVersion string, includeCache bool)` 与 `CommitCrossVersionImport(...)`。
   - 流程：并行扫描源版本与目标版本 → 按规范化 `strings.ToLower(mod.ID)` 求交集 → 仅列出共同存在且源版本有配置的模组 → 直接从源目录复制到目标目录。
2. **修复新版本“未启动无 `config/` 目录”导致的路径逃逸 Bug**
   - 判定版本隔离优先检查 `versions/<target>/mods` 是否存在（或提供“强制写入版本隔离目录”开关），写入前自动创建 `versions/<target>/config`。
3. **导入前自动快照（Pre-Import Rollback Backup）**
   - 覆盖目标版本任何文件之前，自动将被覆盖的旧文件打包到 `<backupDir>/_rollback/before_import_<target>_<ts>.zip`，一旦导入后新版本启动报错可一键回滚。
4. **修复 `RestoreReviewModal` 默认勾选与共享路径去重**
   - 区分 **纯配置（默认勾选）** 与 **缓存/大体积数据目录（`../` 开头，默认不勾选）**。
   - 按 `src_rel` 去重展示，标注关联的所有模组名。

### P1（显著提升跨版本成功率与“免手动改设置”覆盖度）
5. **增强扫描器元数据解析**
   - TOML 解析替换为正规 Go TOML 解析库（如 `github.com/pelletier/go-toml/v2`），正确读取全部 `[[mods]]` 区块。
   - 补齐 Jar-in-Jar 识别：解析 `fabric.mod.json` 的 `jars` 数组与 `META-INF/jarjar/metadata.json`。
6. **可选同步 `options.txt` 中的模组按键（`key_*`）**
   - 读取源与目标 `options.txt` 的 `version:`（确认均为 1.13+ GLFW 格式，即 `version >= 1519`）。
   - 仅提取并合并 `key_` 开头行，绝不覆盖视频/资源包/DataVersion 等原版字段。
7. **规则化配置文件风险标签**
   - 内置轻量规则表：标记 `sodium-options.json`（跨大版本慎导）、`*.toml`（NightConfig 可能自动重置 `.bak`）、`../Distant_Horizons*` / `../voxy`（缓存目录默认关闭）。

### P2（进阶：配置智能合并）
8. **JSON / TOML 键级安全合并（Key-level Merge）**
   - 当目标版本已启动并生成新版默认配置时，以目标版本的新配置文件为骨架，仅将源文件中同名且类型一致的键值覆盖进去，既保留用户自定义设置，又完整保留新版新增配置项与注释。

---

## 6. 参考来源（Primary Sources）

### 本地代码库引用
- `internal/scanner/scanner.go:55-75`（版本目录扫描）
- `internal/scanner/scanner.go:132-295`（JAR 元数据解析：Fabric/Forge/NeoForge/mcmod.info）
- `internal/scanner/scanner.go:321-366, 465-514`（配置文件与特殊数据目录匹配）
- `internal/scanner/scanner.go:401-412`（版本隔离目录回退逻辑）
- `internal/backup/backup.go:25-71, 290-295`（Manifest 清单结构与还原分析模型）
- `internal/backup/backup.go:362-453`（`PrepareRestore` 模组交集与版本比对）
- `internal/backup/backup.go:456-563`（`CommitRestore` 隔离路径判定与覆写逻辑）
- `internal/app/service.go:127-279`（服务层编排）
- `frontend/src/components/RestoreReviewModal.vue:23-63, 105-157`（兼容性复核弹窗）
- `frontend/src/views/WorkbenchView.vue:236-335, 473-521`（备份/还原前端流程）

### 官方文档与生态资料
- **Fabric `fabric.mod.json` 规范与嵌套 JAR (`jars`)**：Fabric Wiki / Fabric Docs (`wiki.fabricmc.net` / `docs.fabricmc.net`)
- **NeoForge `neoforge.mods.toml`、`ModConfigSpec` 与 Jar-in-Jar (`META-INF/jarjar/metadata.json`)**：NeoForged Official Documentation (`docs.neoforged.net`)
- **NightConfig / ForgeConfigSpec 解析异常与 `.bak` 自动重置机制**：NeoForge / Forge 官方文档与 Issue 记录
- **Minecraft `options.txt` 格式与 1.12.2 → 1.13+ 键码变更**：Minecraft Wiki (`key_*` 前缀与 LWJGL 整数 → GLFW 字符串键码迁移)
- **主流模组跨版本配置行为**：Sodium (`sodium-options.json` & `sodium-fingerprint.json`)、MaLiLib (Litematica/Tweakeroo/MiniHUD)、Xaero's Minimap/WorldMap、Distant Horizons (`DistantHorizons.toml` 与 WAL 模式 SQLite `Distant_Horizons_server_data`)、Cloth Config (AutoConfig) & YACL
