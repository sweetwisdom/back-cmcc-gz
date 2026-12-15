// 版本只在 mygo.json 维护。命令行参数与发布标签只能校验版本，不能覆盖它。
import { readFileSync } from "node:fs";
const { version } = JSON.parse(readFileSync(new URL("../mygo.json", import.meta.url), "utf8"));
const part = "(0|[1-9]\\d*)";
if (!new RegExp(`^${part}\\.${part}\\.${part}$`).test(version) ||
    version.split(".").some(n => Number(n) > 65535)) {
  throw new Error("mygo.json 需要 X.Y.Z 正式版本号，各段须在 0–65535 之间");
}
const expected = process.argv[2];
if (expected && expected.replace(/^v/, "") !== version) {
  throw new Error(`构建版本 ${expected} 与 mygo.json 中的 ${version} 不一致`);
}
if (process.env.GITHUB_REF_TYPE === "tag" && process.env.GITHUB_REF_NAME !== "v" + version) {
  throw new Error(`发布标签必须为 v${version}`);
}
console.log(version);
