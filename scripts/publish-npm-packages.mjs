import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { spawnSync } from "node:child_process";
import { targets } from "./npm-targets.mjs";

const scriptDir = dirname(fileURLToPath(import.meta.url));
const packageRoot = resolve(scriptDir, "..");
const repoRoot = packageRoot;
const nativeRoot = resolve(repoRoot, "dist", "harness-linter-npm");

function run(args) {
	const result = spawnSync("npm", args, {
		cwd: packageRoot,
		stdio: "inherit",
	});
	if (result.error) {
		throw result.error;
	}
	if (result.status !== 0) {
		throw new Error(`npm ${args.join(" ")} failed with ${result.status}`);
	}
}

for (const target of targets) {
	run(["publish", resolve(nativeRoot, target.dir), "--access", "public"]);
}
run(["publish", resolve(nativeRoot, "root"), "--access", "public"]);
