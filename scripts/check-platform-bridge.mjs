import assert from 'node:assert/strict'
import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('../apps/native/', import.meta.url))
const read = (path) => readFileSync(join(root, path), 'utf8')
const generate = process.argv.includes('--generate')
const source = read('pigeons/platform_bridge.dart')
const version = read('pubspec.yaml').match(/^  pigeon: (\d+\.\d+\.\d+)$/m)[1]
const prefix = 'dev.flutter.pigeon.' + source.match(/dartPackageName: '([^']+)'/)[1] + '.'
const errors = source
  .match(/enum BridgeError\s*\{([^}]+)\}/)[1]
  .split(',')
  .map((s) => s.trim())
  .filter(Boolean)
const operations = []
// Accept only the primitive subset understood by both Pigeon and ArkTS.
// A new data type requires an explicit wire format review and codec vectors.
for (const [, direction, api, body] of source.matchAll(
  /@(Host|Flutter)Api\(\)\s+abstract class (\w+)\s*\{([^}]+)\}/g,
)) {
  for (const signature of body
    .split(';')
    .map((s) => s.trim())
    .filter(Boolean)) {
    const match = signature.match(/^(@async\s+)?(void|bool|String\??) (\w+)\((?:String (\w+))?\)$/)
    assert(match, 'Unsupported bridge declaration: ' + signature)
    const [, asyncMarker, result, name, parameter] = match
    operations.push({
      channel: prefix + api + '.' + name,
      direction,
      async: !!asyncMarker,
      result,
      arguments: parameter ? [{ name: parameter, type: 'String' }] : [],
    })
  }
}
assert.equal(operations.length, 15, 'Review the controlled operation list and vectors')
assert.equal(new Set(operations.map((op) => op.channel)).size, operations.length)
const outputs = ['dartOut', 'kotlinOut', 'swiftOut'].map(
  (option) => source.match(new RegExp(option + ":\\s*'([^']+)'"))[1],
)
for (const path of outputs) {
  const text = read(path)
  assert(text.includes('Pigeon (v' + version + ')'), 'Pigeon version mismatch: ' + path)
  const channels = text.match(/dev\.flutter\.pigeon\.\w+\.\w+\.\w+/g)
  assert.deepEqual(channels.sort(), operations.map((op) => op.channel).sort(), path)
  for (const [i, code] of errors.entries()) {
    const token = path.endsWith('.kt')
      ? code.replace(/[A-Z]/g, (c) => '_' + c).toUpperCase() + '(' + i + ')'
      : path.endsWith('.swift')
        ? 'case ' + code + ' = ' + i
        : '  ' + code
    assert(text.includes(token), path + ' missing ' + token)
  }
  if (generate) writeFileSync(join(root, path), text.replace(/[ \t]+$/gm, ''))
}

const vectors = [
  { value: [], hex: '0c00' },
  { value: [null], hex: '0c0100' },
  { value: [false], hex: '0c0102' },
  { value: [true], hex: '0c0101' },
  { value: ['x'], hex: '0c01070178' },
  { value: ['keyInvalidated', null, null], hex: '0c03070e6b6579496e76616c6964617465640000' },
]
const manifest = { version: 1, pigeon: version, codec: 'StandardMessageCodec', errors, operations, vectors }
const ets = `// Generated from pigeons/platform_bridge.dart. Do not edit.
// Pass decoded StandardMessageCodec messages to handle. A distribution may
// install hardware handlers here. Unsupported methods always fail closed.
export const hostChannels: string[] = [
${operations
  .filter((op) => op.direction === 'Host')
  .map((op) => "  '" + op.channel + "',")
  .join('\n')}
]
export const flutterChannels: string[] = [
${operations
  .filter((op) => op.direction === 'Flutter')
  .map((op) => "  '" + op.channel + "',")
  .join('\n')}
]
export enum BridgeError {
${errors.map((code) => '  ' + code + " = '" + code + "',").join('\n')}
}

export class PlatformBridge {
  handle(channel: string, args: Array<string> | null): Array<string | boolean | null> {
    if (!hostChannels.includes(channel)) return [BridgeError.failed, null, null]
    switch (channel) {
      case '${prefix}PushPort.isSupported':
      case '${prefix}LocalAuthenticationPort.hardwareAvailable':
        return [false]
      default:
        return [BridgeError.unavailable, null, null]
    }
  }
}
`
for (const [path, content] of [
  ['ohos_template/PlatformBridge.manifest.json', JSON.stringify(manifest, null, 2) + '\n'],
  ['ohos_template/PlatformBridge.gen.ets', ets],
]) {
  if (generate) writeFileSync(join(root, path), content)
  else assert.equal(read(path), content, path + ' drifted from Pigeon')
}
console.log('Checked', operations.length, 'Pigeon operations and', errors.length, 'error codes')
