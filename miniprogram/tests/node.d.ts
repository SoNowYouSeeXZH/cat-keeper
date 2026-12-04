// 测试只用到少量 Node 内置函数，在这里声明它们的类型。
// 不用 @types/node：本地那份是 miniprogram-ci 间接带进来的旧版本（16.x），既没有 node:test，也和新版 TypeScript 不兼容。
declare module 'node:test' {
  export interface TestContext {
    after(fn: () => void): void
  }
  export function describe(name: string, fn: () => void): void
  export function it(name: string, fn: (t: TestContext) => void | Promise<void>): void
}

declare module 'node:assert/strict' {
  export function equal(actual: unknown, expected: unknown, message?: string): void
  export function deepEqual(actual: unknown, expected: unknown, message?: string): void
  export function ok(value: unknown, message?: string): asserts value
  export function match(actual: string, expected: RegExp, message?: string): void
  export function rejects(promise: Promise<unknown>, check: (err: unknown) => boolean): Promise<void>
}

// 回归测试读取真实模板，并在隔离环境中执行页面代码；这些能力不需要额外安装依赖。
declare const __dirname: string

declare module 'node:fs' {
  export function readFileSync(path: string, encoding: 'utf8'): string
}

declare module 'node:path' {
  export function resolve(...paths: string[]): string
}

declare module 'node:vm' {
  export function runInNewContext(code: string, sandbox: object): unknown
}
