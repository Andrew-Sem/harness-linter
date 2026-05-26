import { spawnSync } from "node:child_process";
import { existsSync } from "node:fs";
import { createRequire } from "node:module";
import { dirname, join } from "node:path";

const require = createRequire(import.meta.url);

const platformPackages = {
	darwin: {
		arm64: "@andrew-semyonov/harness-linter-darwin-arm64",
		x64: "@andrew-semyonov/harness-linter-darwin-x64",
	},
	linux: {
		arm64: "@andrew-semyonov/harness-linter-linux-arm64",
		x64: "@andrew-semyonov/harness-linter-linux-x64",
	},
	win32: {
		arm64: "@andrew-semyonov/harness-linter-win32-arm64",
		x64: "@andrew-semyonov/harness-linter-win32-x64",
	},
};

function resolvePlatformPackage() {
	const byArch = platformPackages[process.platform];
	const packageName = byArch?.[process.arch];
	if (!packageName) {
		throw new Error(
				`Unsupported platform: ${process.platform}-${process.arch}. ` +
				"Supported targets are darwin-arm64, darwin-x64, linux-arm64, linux-x64, win32-arm64, and win32-x64.",
		);
	}
	return packageName;
}

function resolveBinary(command) {
	const packageName = resolvePlatformPackage();
	let packageJsonPath;
	try {
		packageJsonPath = require.resolve(`${packageName}/package.json`);
	} catch (error) {
		throw new Error(
			`Could not find native package ${packageName}. ` +
				"Reinstall @andrew-semyonov/harness-linter with optional dependencies enabled.",
			{ cause: error },
		);
	}

	const binaryName = process.platform === "win32" ? `${command}.exe` : command;
	const binaryPath = join(dirname(packageJsonPath), "bin", binaryName);
	if (!existsSync(binaryPath)) {
		throw new Error(`Native binary is missing: ${binaryPath}`);
	}

	return binaryPath;
}

export function runBinary(command) {
	let binaryPath;
	try {
		binaryPath = resolveBinary(command);
	} catch (error) {
		console.error(error.message);
		process.exit(1);
	}

	const result = spawnSync(binaryPath, process.argv.slice(2), {
		stdio: "inherit",
	});

	if (result.error) {
		console.error(result.error.message);
		process.exit(1);
	}

	if (result.signal) {
		process.kill(process.pid, result.signal);
		process.exit(1);
	}

	process.exit(result.status ?? 1);
}
