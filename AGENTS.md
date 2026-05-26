# Harness Linter

Harness Linter is a native CLI distributed as an npm package.

## Quality Checks

Run at the end of every task:

```bash
npm run lint:repo
npm test
npm run build
```

`README.md` is the source for the npm package README. The npm package itself is
assembled under the ignored dist staging directory by `npm run build:npm`.
