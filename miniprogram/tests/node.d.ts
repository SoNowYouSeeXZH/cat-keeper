// 测试只用到 node:test 和 node:assert/strict 里的几个函数，在这里声明它们的类型。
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
  export function ok(value: unknown, message?: string): void
}
