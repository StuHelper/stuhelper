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

const purposes = doc.components.schemas.DeliveryPurpose.enum
assert.deepEqual(purposes, ['public_cacheable', 'explicit_export', 'memory_only'])
const binary = []
for (const [path, verbs] of Object.entries(doc.paths)) {
  for (const [method, op] of Object.entries(verbs)) {
    if (!JSON.stringify(op).includes('application/octet-stream')) continue
    let purpose = 'null'
    if (method === 'get') {
      const wire = op['x-delivery-purpose']
      assert(purposes.includes(wire), op.operationId)
      for (const status of [200, 206, 307]) {
        const response = op.responses[status]
        if (!response) continue
        const header = response.headers?.['X-StuHelper-Delivery-Purpose']
        assert(header?.required && header.schema.$ref === '#/components/schemas/DeliveryPurpose', op.operationId)
      }
      purpose = 'DeliveryPurpose.' + wire.replace(/_([a-z])/g, (_, c) => c.toUpperCase())
    }
    binary.push("  " + op.operationId + "('" + method.toUpperCase() + "', '" + path + "', " + purpose + ")")
  }
}
assert.equal(binary.length, 21, 'Review binary transfer support')
assert.ok(binary.some((entry) => entry.includes("getSchoolWikiRevisionImage('GET'")))
writeFileSync('apps/native/lib/api/binary.gen.dart', `// Generated from OpenAPI. Do not edit.
import 'generated/api.dart' show DeliveryPurpose;

enum BinaryEndpoint {
${binary.join(',\n')};

  const BinaryEndpoint(this.method, this.template, this.deliveryPurpose);
  final DeliveryPurpose? deliveryPurpose;
  final String method;
  final String template;
}
`)
writeFileSync('apps/native/.dart_tool/native.json', JSON.stringify(doc) + '\n')
