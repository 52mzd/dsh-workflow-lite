// Export the existing host as a self-contained native Codex plugin. Registration,
// cache updates and hook trust remain under Codex's control.
import { chmodSync, copyFileSync, mkdirSync, readFileSync, renameSync, rmSync, mkdtempSync, writeFileSync, lstatSync } from "node:fs";
import { dirname, isAbsolute, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const pkg = fileURLToPath(new URL("..", import.meta.url));
const usage = "specrune-codex bundle --out <新目录> [--cli <specrune 绝对路径>]";
const icon = "./assets/specrune.svg";
const skill = "skills/specrune-goal";
const executable = skill + "/scripts/specrune-goal";

export function exportBundle(out, cli) {
  if (lstatSync(out, { throwIfNoEntry: false })) throw new Error("输出路径已存在 " + out);
  if (cli && (!isAbsolute(cli) || /[\r\n]/.test(cli))) throw new Error("需要本机 CLI 绝对路径");
  const { version } = JSON.parse(readFileSync(join(pkg, "package.json"), "utf8"));
  const hooks = JSON.parse(readFileSync(join(pkg, "hooks.json"), "utf8"));
  if (cli) {
    const quoted = '"' + cli.replace(/["$\\\x60]/g, "\\$&") + '"';
    for (const groups of Object.values(hooks.hooks)) {
      for (const group of groups) for (const entry of group.hooks) {
        if (entry.command === "specrune codex-hook") entry.command = quoted + " codex-hook";
      }
    }
  }
  hooks.hooks.PreToolUse = [{
    matcher: "Bash",
    hooks: [{ type: "command", command: '"${PLUGIN_ROOT}/' + executable + '" hook', timeout: 5 }],
  }];
  const manifest = {
    name: "specrune", version,
    description: "SpecRune 会话上下文、工作流与单任务 Goal",
    skills: "./skills/",
    interface: {
      displayName: "SpecRune",
      shortDescription: "规划、评审和归档已授权的 SpecRune 任务",
      category: "Productivity", developerName: "SpecRune",
      composerIcon: icon, composerIconDark: icon, logo: icon, logoDark: icon,
      brandColor: "#242943",
    },
  };
  const temp = mkdtempSync(join(dirname(out), ".specrune-bundle-"));
  try {
    const path = (file) => {
      const target = join(temp, file);
      mkdirSync(dirname(target), { recursive: true, mode: 0o700 });
      return target;
    };
    const put = (file, doc) => writeFileSync(path(file), JSON.stringify(doc, null, 2) + "\n");
    put(".codex-plugin/plugin.json", manifest);
    put("hooks/hooks.json", hooks);
    copyFileSync(join(pkg, icon), path(icon));
    const source = join(pkg, "goal/specrune-goal");
    const instructions = readFileSync(join(source, "SKILL.md"), "utf8");
    writeFileSync(path(join(skill, "SKILL.md")), instructions.replaceAll("$specrune-goal", "$specrune:specrune-goal"));
    copyFileSync(join(source, "agents/openai.yaml"), path(join(skill, "agents/openai.yaml")));
    const platform = process.platform + "-" + process.arch;
    const binary = join(pkg, "native", platform, "specrune-goal");
    copyFileSync(binary, path(executable));
    chmodSync(path(executable), 0o755);
    renameSync(temp, out);
  } finally {
    rmSync(temp, { recursive: true, force: true });
  }
}

export function main(args) {
  if (args[0] === "--help" || args[0] === "-h") {
    console.log(usage);
    return 0;
  }
  const [flag, out, option, cli] = args;
  if (flag !== "--out" || !out || !(args.length === 2 || (args.length === 4 && option === "--cli" && cli))) {
    console.error(usage);
    return 2;
  }
  exportBundle(resolve(out), cli);
  console.log("已导出 Codex 插件 " + resolve(out));
  return 0;
}
