// The API and the health service as the clients of @connectrpc/connect-node and @grpc/grpc-js see them.
const loader = require('@grpc/proto-loader'); const grpc = require('@grpc/grpc-js'); const { createClient } = require('@connectrpc/connect'); const node = require('@connectrpc/connect-node')
const { createFileRegistry, fromBinary, create } = require('@bufbuild/protobuf'); const { FileDescriptorProtoSchema, FileDescriptorSetSchema } = require('@bufbuild/protobuf/wkt')
const HEALTH = `syntax = "proto3"; package grpc.health.v1;
message HealthCheckRequest { string service = 1; }
message HealthCheckResponse { enum ServingStatus { UNKNOWN = 0; SERVING = 1; NOT_SERVING = 2; SERVICE_UNKNOWN = 3; } ServingStatus status = 1; }
message HealthListRequest {}
message HealthListResponse { map<string, HealthCheckResponse> statuses = 1; }
service Health { rpc Check(HealthCheckRequest) returns (HealthCheckResponse); rpc List(HealthListRequest) returns (HealthListResponse); rpc Watch(HealthCheckRequest) returns (stream HealthCheckResponse); }`

// Every client has the methods of the service as `name(request) -> Promise`, and `watch`.
function clients (file, service, port) {
  const def = loader.loadSync(file, { longs: Number, enums: String, defaults: false, bytes: Buffer })
  const files = Object.values(def).find(d => d.fileDescriptorProtos).fileDescriptorProtos.map(b => fromBinary(FileDescriptorProtoSchema, b))
  // The loader shortens the names of types and leaves out the JSON names.
  const names = []; const walk = (at, m) => { names.push(`${at}.${m.name}`); for (const x of [...m.nestedType ?? [], ...m.enumType ?? []]) walk(`${at}.${m.name}`, x) }
  for (const f of files) for (const m of [...f.messageType, ...f.enumType]) walk('.' + f.package, m)
  const mend = m => { for (const f of m.field) { f.jsonName = f.name; if (f.typeName) f.typeName = names.find(n => n.endsWith('.' + f.typeName)) ?? f.typeName } m.nestedType.forEach(mend) }
  for (const f of files) { f.messageType.forEach(mend); for (const s of f.service) for (const m of s.method) { m.inputType = names.find(n => n.endsWith('.' + m.inputType)) ?? m.inputType; m.outputType = names.find(n => n.endsWith('.' + m.outputType)) ?? m.outputType } }
  const desc = createFileRegistry(create(FileDescriptorSetSchema, { file: files })).getService(service)
  const all = {}
  for (const [name, make, options] of [
    ['connect json', node.createConnectTransport, { httpVersion: '1.1', useBinaryFormat: false }],
    ['connect h2', node.createConnectTransport, { httpVersion: '2', useBinaryFormat: true }],
    ['grpc-web', node.createGrpcWebTransport, { httpVersion: '1.1' }], ['grpc-web h2', node.createGrpcWebTransport, { httpVersion: '2' }],
    ['connect grpc', node.createGrpcTransport, { httpVersion: '2' }], ['grpc gzip', node.createGrpcTransport, { httpVersion: '2', sendCompression: node.compressionGzip, compressMinBytes: 0 }],
    ['connect gzip', node.createConnectTransport, { httpVersion: '1.1', sendCompression: node.compressionGzip, compressMinBytes: 0 }]
  ]) all[name] = createClient(desc, make({ baseUrl: `http://127.0.0.1:${port}`, ...options }))
  let type = grpc.loadPackageDefinition(def); for (const part of service.split('.')) type = type[part]
  for (const [name, options] of [['grpc-js', {}], ['grpc-js gzip', { 'grpc.default_compression_algorithm': 2 }]]) {
    const c = new type(`127.0.0.1:${port}`, grpc.credentials.createInsecure(), options)
    all[name] = new Proxy({}, { get: (_, m) => m === 'close' ? () => c.close() : (q, o = {}) => type.service[m[0].toUpperCase() + m.slice(1)].responseStream ? c[m](q) : new Promise((res, rej) => c[m](q, o.timeoutMs ? { deadline: Date.now() + o.timeoutMs } : {}, (e, r) => e ? rej(e) : res(r))) })
  }
  return all
}
const code = async call => { try { await call; return 0 } catch (e) { return e.code === 3 ? e.message : e.code ?? e.stack } }
module.exports = { clients, code, HEALTH }
