# SpecRune 任务投影

桌面端的 Go 服务把单个任务的元数据、工作流定义、产物信息和已限定任务范围的工具调用交给 `Engine.Project`。Goja 只运行随应用编译的静态代码。工作区输入以 JSON 传递，运行时没有 Node、宿主文件接口或网络接口。不同会话各自解析，刷新后清空会话缓存。移动端和 Web 构建不包含 Goja 和生成文件。

`bridge.mjs` 直接导入仓库的 [步骤识别](../../../src/sources/specrune/steps.ts)、[投影](../../../src/sources/specrune/projection.ts) 和 [图生成](../../../src/sources/specrune/graph.ts)。缺少有效定义时使用原版标准步骤。`artifacts.mjs` 用 Go 传入的文件名和大小替代磁盘访问。为支持原版步骤 1.5 的推断，另传 PRD 前 64 KiB 和两份清单各自是否含非空行。验收条件在预览范围以外时仍可识别显式步骤或历史记录。

- `Steps` 对应当前视图，完整视图包括尚未触发的定义。
- `Recorded` 保留原版跟随视图的步骤，包括缺少事件时的阶段占位。
- `Evidence` 只包含有记录或产物佐证的步骤。标准调研步骤仅接收任务目录中是否有合格调研报告的标记，不接收报告路径或正文。验收项和报告补出的步骤只用于展示。
- `History` 保留有依据的会话和投影记录，供同一任务下次刷新使用。旧版 DSH 保存的多张卡片中，只有编号与标题的卡片可以展示。即使同图中有其他真实回执，也不能给这些卡片补上执行记录。
- `Cursor` 来自主会话有效的 `specrune context --mode phase --step` 调用。历史记录和阶段占位不会自动生成游标。
- `LatestID` 和 `LatestAt` 表示本次收到的带时间证据中最新的一条。依照[原版规则](../../../src/sources/specrune/task.ts)，其他步骤出现更晚的工具证据会让旧游标失效。跟随服务对 DSH 保存的游标做相同检查。

## 更新与验证

修改桥接文件或原版规则后，在仓库根目录运行以下命令。使用支持 TypeScript 类型擦除的 Node 和仓库锁定的 pnpm 依赖即可。

```sh
pnpm install --frozen-lockfile
cd native
go generate ./internal/projection
node internal/projection/build.mjs --check
go test -tags=upstream -count=1 ./internal/projection
```

提交更新后的 `projection.generated.js`。带 `upstream` 标签的测试会用临时任务目录直接执行原版 TypeScript，对照步骤、游标、节点和连线。常规 Go 构建和测试只使用嵌入文件。
