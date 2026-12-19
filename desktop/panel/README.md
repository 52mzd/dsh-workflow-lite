# SpecRune 面板

`vendor/` 保留 [SpecRune](https://github.com/SpecRune/SpecRune) 的五个原文件。许可证来自仓库根目录，其余四个文件来自 `plugins/dsh/`，相对路径不变。桌面适配放在 `host.mjs`、`subprocess.mjs` 和 `../src/panel/` 中。

在 `desktop/` 执行以下命令。

| 命令 | 用途 |
| --- | --- |
| `npm run specrune` | 只读校验下方记录。若存在同级仓库 `../../SpecRune`，同时逐项比对。 |
| `npm run specrune -- --check /path/to/SpecRune` | 与指定仓库比对。找不到文件或内容不同会返回非零退出码。 |
| `npm run specrune -- --sync` | 从同级仓库更新五个文件及下方记录。可在末尾指定其他仓库路径。 |

CI 可直接执行 `node scripts/specrune.mjs --check`，无需安装依赖或下载 SpecRune。同步前请确认来源可信。同步后检查差异，运行 `npm run build` 和 `npm test`。记录中的版本来自面板所属插件包。五个文件与来源仓库的 HEAD 完全一致时才记录提交号。

<!-- specrune-lock -->
```json
{
  "version": "0.3.0",
  "commit": "15a8645c8dcc3e75c63647ed30a554cde41fff4c",
  "sha256": {
    "LICENSE": "f4ac6730bab3e5410ba6a78385973fcd8fcf296167b4f9cdf8062500daa7b462",
    "package.json": "3613f65c0025d7ab23e3a17b78c8f6d08b877963ffc2b3c448d7749830ad467d",
    "state-dir.mjs": "46a38441e6f983d62dc0e9445a3c588fd2ec99dba8f150d726c057405b533bcc",
    "panel/lib/client.js": "767f08fce031b529f3a421122ee9dc1a7a2a493309e70e57b02a4a68f2db844b",
    "panel/lib/index.js": "0c429964561bf05cacce0d47be51c50b64e2f50b183081b107f77d1dac46ce82"
  }
}
```
<!-- /specrune-lock -->
