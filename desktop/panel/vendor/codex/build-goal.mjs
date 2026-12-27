// Build only on the packager. No Go installation, downloads, or lifecycle scripts on user machines.
import { execFileSync } from "node:child_process";
import { mkdirSync } from "node:fs";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const source = fileURLToPath(new URL("./goal-runtime", import.meta.url));
const targets = ["darwin-arm64", "darwin-x64", "linux-arm64", "linux-x64"];

export function buildGoal(outDir, version, platforms = targets) {
  if (!/^[0-9A-Za-z.+-]+$/.test(version)) throw new Error("Invalid Goal version");
  for (const platform of platforms) {
    if (!targets.includes(platform)) throw new Error("Unsupported Goal target " + platform);
    const [os, arch] = platform.split("-");
    const dir = resolve(outDir, "native", platform);
    mkdirSync(dir, { recursive: true });
    execFileSync("go", [
      "build", "-trimpath", "-buildvcs=false", "-ldflags", "-s -w -X main.version=" + version,
      "-o", join(dir, "specrune-goal"), ".",
    ], {
      cwd: source, stdio: "inherit",
      env: { ...process.env, CGO_ENABLED: "0", GOOS: os, GOARCH: arch === "x64" ? "amd64" : arch,
        GOWORK: "off", GOPROXY: "off" },
    });
  }
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  buildGoal(resolve(source, ".."), "dev", [process.platform + "-" + process.arch]);
}
