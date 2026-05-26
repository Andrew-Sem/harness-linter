export const scope = "@andrew-semyonov";
export const rootPackageName = `${scope}/harness-linter`;

export const targets = [
	{
		dir: "darwin-arm64",
		name: `${scope}/harness-linter-darwin-arm64`,
		goos: "darwin",
		goarch: "arm64",
		nodeOs: "darwin",
		nodeCpu: "arm64",
		extension: "",
	},
	{
		dir: "darwin-x64",
		name: `${scope}/harness-linter-darwin-x64`,
		goos: "darwin",
		goarch: "amd64",
		nodeOs: "darwin",
		nodeCpu: "x64",
		extension: "",
	},
	{
		dir: "linux-arm64",
		name: `${scope}/harness-linter-linux-arm64`,
		goos: "linux",
		goarch: "arm64",
		nodeOs: "linux",
		nodeCpu: "arm64",
		extension: "",
	},
	{
		dir: "linux-x64",
		name: `${scope}/harness-linter-linux-x64`,
		goos: "linux",
		goarch: "amd64",
		nodeOs: "linux",
		nodeCpu: "x64",
		extension: "",
	},
	{
		dir: "win32-x64",
		name: `${scope}/harness-linter-win32-x64`,
		goos: "windows",
		goarch: "amd64",
		nodeOs: "win32",
		nodeCpu: "x64",
		extension: ".exe",
	},
	{
		dir: "win32-arm64",
		name: `${scope}/harness-linter-win32-arm64`,
		goos: "windows",
		goarch: "arm64",
		nodeOs: "win32",
		nodeCpu: "arm64",
		extension: ".exe",
	},
];
