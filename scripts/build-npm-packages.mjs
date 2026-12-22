import {
	chmodSync,
	cpSync,
	mkdirSync,
	readFileSync,
	rmSync,
	writeFileSync,
} from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { spawnSync } from "node:child_process";
import { rootPackageName, targets } from "./npm-targets.mjs";

const scriptDir = dirname(fileURLToPath(import.meta.url));
const packageRoot = resolve(scriptDir, "..");
const repoRoot = packageRoot;
const nativeRoot = join(repoRoot, "dist", "harness-linter-npm");
const mainPackage = JSON.parse(
	readFileSync(join(packageRoot, "package.json"), "utf8"),
);
const license = readFileSync(join(packageRoot, "LICENSE"), "utf8");
const readme = readFileSync(join(packageRoot, "README.md"), "utf8");
const commands = ["harnesslint", "harnessfix"];

function run(command, args, options = {}) {
	const result = spawnSync(command, args, {
		cwd: packageRoot,
		stdio: "inherit",
		...options,
	});
	if (result.error) {
		throw result.error;
	}
	if (result.status !== 0) {
		throw new Error(`${command} ${args.join(" ")} failed with ${result.status}`);
	}
}

function writeJson(path, value) {
	writeFileSync(path, `${JSON.stringify(value, null, 2)}\n`);
}

mkdirSync(nativeRoot, { recursive: true });

const rootPackage = join(nativeRoot, "root");
rmSync(rootPackage, { force: true, recursive: true });
mkdirSync(rootPackage, { recursive: true });
cpSync(join(packageRoot, "bin"), join(rootPackage, "bin"), { recursive: true });
cpSync(join(packageRoot, "lib"), join(rootPackage, "lib"), { recursive: true });
writeFileSync(join(rootPackage, "LICENSE"), license);
writeFileSync(join(rootPackage, "README.md"), readme);
writeJson(join(rootPackage, "package.json"), {
	name: rootPackageName,
	version: mainPackage.version,
	description: mainPackage.description,
	type: mainPackage.type,
	license: mainPackage.license,
	repository: mainPackage.repository,
	bin: mainPackage.bin,
	files: ["bin", "lib"],
	engines: mainPackage.engines,
	optionalDependencies: mainPackage.optionalDependencies,
	publishConfig: mainPackage.publishConfig,
});

for (const target of targets) {
	const targetRoot = join(nativeRoot, target.dir);
	const binRoot = join(targetRoot, "bin");
	rmSync(targetRoot, { force: true, recursive: true });
	mkdirSync(binRoot, { recursive: true });

	writeJson(join(targetRoot, "package.json"), {
		name: target.name,
		version: mainPackage.version,
		description: `${mainPackage.description} (${target.dir} native binaries).`,
		license: mainPackage.license,
		os: [target.nodeOs],
		cpu: [target.nodeCpu],
		files: ["bin"],
		publishConfig: {
			access: "public",
		},
	});
	writeFileSync(join(targetRoot, "LICENSE"), license);

	for (const command of commands) {
		const output = join(binRoot, `${command}${target.extension}`);
		run(
			"go",
			[
				"build",
				"-trimpath",
				`-ldflags=-s -w -X main.version=${mainPackage.version}`,
				"-o",
				output,
				`./cmd/${command}`,
			],
			{
				env: {
					...process.env,
					CGO_ENABLED: "0",
					GOOS: target.goos,
					GOARCH: target.goarch,
				},
			},
		);
		chmodSync(output, 0o755);
	}
}
