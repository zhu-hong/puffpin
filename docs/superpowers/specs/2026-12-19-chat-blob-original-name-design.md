# 聊天缓存 blob 文件名带原文件名设计

状态：已实施（2026-12-19）

## 意图

上传缓存落在 `blobs/<64 位 hash>`，在 Finder 或文件管理器里看不出是什么文件。新上传的 blob 在 hash 后面带上清洗并截断过的原文件名，方便人直接识别。已经存在的旧 blob 保持原样，不做迁移或改名。

本方案只改磁盘上的 blob 文件名和相应的查找、统计、清理逻辑。`Hash`、文件 ID、原文件名、消息结构、HTTP/WS 接口和前端都保持不变。

## 目标

- 新上传完成后，blob 文件名是 `blobs/<hash>-<原文件名>`；原文件名先经过清洗和长度限制，没有可用名字时退回 `blobs/<hash>`。
- 同一内容第一次上传时的文件名固定下来；之后同一内容用别的文件名秒传，仍复用同一个 blob，不改名。
- 已有 blob 不因为新上传而被改名、重建或重复写入；旧的无后缀 blob 继续可读、可秒传、可计入缓存、可清理。
- 去重、秒传、缓存清理、Wails 文件读取等现有行为不变。

## 非目标

- 不迁移旧的裸 hash 文件；不补后缀，不按内容嗅探猜扩展名。
- 不改 `File.Name`、`File.Mime`、`Hash`，也不改下载时的文件名。
- 不把原文件名放进 sidecar、manifest 或数据库；不在文件管理器里提供一个「别名」列表。
- 不改前端、接口、文件大小上限、分片、哈希或上传协议。

## 文件名规则

新增纯函数 `domain.BlobDisplayName(name string) string`，返回可拼到 `<hash>-` 后面的文件名部分，失败返回空字符串。

- 从原文件名取最后一段路径（正常已由 `CleanName` 保证无路径分隔符，这里仍兜底）。
- 把 `<>:"/\|?*`、控制字符、bidi 等不可打印字符替换成 `_`（`unicode.IsPrint` 为 false 的字符）；其他 Unicode 字母（包括中文）、空格、点和短横保留。
- 去掉首尾空白和末尾的点/空格，避免 Windows 吃掉它们。清洗后为空、`.` 或 `..` 时返回空。
- 最后一个点在第一位之后，且后面是 1–16 个 ASCII 字母数字时，把它当成扩展名；其余情况不分离扩展名。扩展名保留原大小写。`.env`、`README`、`report.` 没有独立扩展名，分别按整段处理。
- 清洗后的原名按 UTF-8 字节数限制在 96 字节以内。超长时只截断文件名主体，保留扩展名，截断后去掉末尾空白；截断后名字为空时退回 `<hash>`。
- 例：`报告-最终.pdf` → `blobs/<hash>-报告-最终.pdf`；`photo.JPG` → `<hash>-photo.JPG`；`archive.tar.gz` → `<hash>-archive.tar.gz`；`a?b: c.txt` → `<hash>-a_b_ c.txt`；`README` → `<hash>-README`。
- 最终单级文件名最长是 64 + 1 + 96 = 161 字节，给 Windows 路径和 macOS 255 字节目录项限制都留出余量。
- 原文件名只是给人看的提示，不是权威类型判断；`File.Mime` 和前端展示仍按原来的来源。

## 写盘与去重

- `uploadSession` 增加 `BlobDisplayName string` 字段，在新建 session（第一次 `Create`）时由该次 `File.Name` 经 `domain.BlobDisplayName` 算出并固定。之后同一 session 附加的其他名称不改变它。
- 完成校验后调用 `PromoteUpload(uploadID, hash, displayName)`。新文件的路径是 `blobs/<hash>-<displayName>`；`displayName` 为空时是 `blobs/<hash>`。
- 判断内容是否已存在必须按 hash 查，不能只查 `blobs/<hash>-<displayName>` 这个具体路径：旧文件可能是 `blobs/<hash>`，之前创建的可能是 `blobs/<hash>-另一个名字`。只要该 hash 已有任何合法 blob 文件名，就丢弃 staging，不创建第二份，也不改名。
- 同一内容后续以另一个文件名重新上传，仍复用已有 blob；`Create` 命中已有 blob 时直接 ready，不调用 `PromoteUpload`，不替换首次的名字。
- 文件写入仍是一次 `os.Rename`（同目录、同文件系统），不先建空目标；文件名变化不改变原子性。

## 读取、统计与清理

- `filestore` 用同一个 blob 名解析器识别两种文件名：64 位小写十六进制（旧格式），或同样的 hash 后跟一个 `-` 和至少一个字符（新格式）。解析结果给出 hash；其它文件一律忽略。
- `BlobSize(hash)`、`OpenBlob(hash)` 按 hash 解析到实际路径。旧 blob 和新 blob 都能读，调用方仍只看 hash。
- `BlobUsage()` 遍历时把两种文件名都计入，按文件实际大小累加。
- `ClearBlobs()` 两种都删除；非 blob 文件仍不碰，返回值仍是释放的字节数。
- `PromoteUpload` 的存在性检查同样按 hash 匹配，确保不会为已有旧 blob 再建一份带名字的文件。
- 实现中只在一个地方维护文件名解析/生成规则，避免统计、清理、读取各自拼字符串或各自改长度限制。

## 涉及文件

- `internal/domain/chatfile/`：新增原文件名清洗与截断纯函数及单测。
- `internal/repo/filestore/store.go`、`store_test.go`：blob 名解析、带原文件名写入、按 hash 查找、使用量和清理。
- `internal/usecase/chatfile/service.go`、`service_test.go`：`uploadSession` 记录首次文件名，`Complete` 传给存储层；更新 `BlobStore` 接口和测试内存实现。
- `api/chatfiles_test.go` 的测试用 blob store 如实现该接口则同步编译适配。
- 不改 `main.go`、前端和 API 协议。

## 验收

- 在空缓存上传 `报告-最终.pdf` 后，实际文件是 `blobs/<hash>-报告-最终.pdf`；`BlobSize`、`OpenBlob`、下载正常，hash 与之前一致。新上传 `photo.JPG` 得到 `blobs/<hash>-photo.JPG`。
- 上传带非法 Windows 字符的名字后，磁盘文件名的非法字符被替换成 `_`，仍能打开和清理；超过 96 字节的名字被截断，扩展名保留。
- 上传 `README`、`.env`、`report.` 等没有合法独立扩展名的名字仍带清洗后的原名（如 `<hash>-README`、`<hash>-report`）；只有清洗后为空时才退回 `<hash>`。
- 同一内容先叫 `report.pdf`，再以 `other.txt` 秒传：目录里仍只有一个 blob，文件名保持 `<hash>-report.pdf`，下载回复中的原文件名仍分别是各自记录的名称。
- 旧的无后缀 `<hash>` 文件在改动后仍能读取、秒传、计入 `BlobUsage`；再次上传同内容不会补名字或产生第二份文件。新格式 blob 也能被统计和清理。
- `ClearBlobs` 同时清掉 `<hash>` 和 `<hash>-<名字>`，不删除目录里的其他文件。
- 原名清洗与截断的单元测试覆盖中文、大小写、多点、点开头、无后缀、末尾点、非法字符、不可打印字符和超长。
- `go test ./...`、`go vet ./...`、`go build ./...` 通过；本次不涉及前端，未改前端。

## 验证结果

- `go test ./...`、`go vet ./...`、`go build ./...` 通过；`git diff --check` 无输出。默认 cgo 链接时出现的 macOS deployment-target 警告与改动前 HEAD 的基线相同，不是这次改动引入。
- `TestBlobDisplayName` 覆盖中文、大小写、多点、点开头、无后缀、末尾点、非法和不可打印字符、96 字节截断并保留扩展名。
- `TestPromoteUploadUsesFirstDisplayName`、`TestNamedAndLegacyBlobsShareLookupUsageAndClear` 覆盖带名字写入、首次名字固定、重复上传不改名、旧裸 hash 兼容、用量统计和清理。
- `TestBlobNameComesFromFirstUpload` 通过：相同内容第一次 `Create` 为 `first?.pdf`，第二次为 `second.txt`，从第二个 ID 完成，存储收到的仍是清洗后的 `first_.pdf`；之后的秒传不覆盖它。
- 另用真实 `filestore.NewInstance` + `chatfile.New` 临时集成检查：`我的报告?.PDF` 落盘为 `<hash>-我的报告_.PDF`，第二次上传与秒传不改名，下载读取正常；临时测试已删除。
