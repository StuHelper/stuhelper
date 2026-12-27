import assert from 'node:assert/strict'
import { readFileSync, writeFileSync } from 'node:fs'

// Huma uses different parameter names for reads by short code and writes
// by UUID. OpenAPI groups both verbs under a single path template.
const doc = JSON.parse(readFileSync('bin/openapi.json'))
for (const name of ['groups', 'resources']) {
  const base = '/api/v1/' + name + '/'
  const read = doc.paths[base + '{short_code}']
  const write = doc.paths[base + '{id}']
  assert.deepEqual(Object.keys(read), ['get'])
  assert(!write.get)
  read.get.parameters.find(p => p.in === 'path' && p.name === 'short_code').name = 'id'
  write.get = read.get
  delete doc.paths[base + '{short_code}']
}

// Extension and future notification values share the same inbox. Keep raw
// response strings for translation and routing. Request filters stay closed.
const notification = doc.components.schemas.Notification.properties
for (const field of ['title_key', 'kind', 'box', 'target_status']) {
  assert.equal(notification[field].type, 'string')
  delete notification[field].enum
}

const binary = []
for (const [path, verbs] of Object.entries(doc.paths)) {
  for (const [method, op] of Object.entries(verbs)) {
    if (!JSON.stringify(op).includes('application/octet-stream')) continue
    binary.push("  " + op.operationId + "('" + method.toUpperCase() + "', '" + path + "')")
  }
}
assert.equal(binary.length, 21, 'Review binary transfer support')
assert.ok(binary.some((entry) => entry.includes("getSchoolWikiRevisionImage('GET'")))
writeFileSync('apps/native/lib/api/binary.gen.dart', `// Generated from OpenAPI. Do not edit.
enum BinaryEndpoint {
${binary.join(',\n')};

  const BinaryEndpoint(this.method, this.template);
  final String method;
  final String template;
}
`)
writeFileSync('apps/native/.dart_tool/native.json', JSON.stringify(doc) + '\n')
