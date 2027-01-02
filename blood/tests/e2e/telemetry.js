// node telemetry.js GATE BASEPORT : metrics and traces as a collector gets them over gRPC and HTTP, wrong
// variables, and silence without them. Scripted collectors, servers and session server. Uses 35 ports.
const mc = require('minecraft-protocol'); const fs = require('fs'); const http = require('http'); const zlib = require('zlib'); const { spawn, spawnSync, execFileSync } = require('child_process'); const end = require('./end')
const loader = require('@grpc/proto-loader'); const grpc = require('@grpc/grpc-js'); const protobuf = require('protobufjs')
const [gate, b0] = process.argv.slice(2); const version = '1.21.4'; const data = require('minecraft-data')(version)
const dir = `${__dirname}/run/telemetry-${b0}`; fs.mkdirSync(dir, { recursive: true })
const ID = '069a79f444e94726a5befca90e38aaf5'; const TRACE = '0af7651916cd43dd8448eb211c80319c'
const kids = []; let steps = 0
const stop = c => { for (const k of kids) k.kill('SIGKILL'); fs.rmSync(dir, { recursive: true, force: true }); process.exit(c) }
const need = (what, ok, extra) => { if (!ok) throw new Error(`${what}: ${JSON.stringify(extra)}`); steps++ }
const sleep = ms => new Promise(r => setTimeout(r, ms))
const until = async (what, f, ms = 10000) => { const t = Date.now(); while (!f()) { if (Date.now() - t > ms) throw new Error('timeout: ' + what); await sleep(20) } steps++ }

// What the test reads of OTLP. Only the numbers of the fields matter.
const proto = (signal, body) => `syntax = "proto3"; package opentelemetry.proto.collector.${signal}.v1;
message Value { oneof value { string s = 1; bool b = 2; int64 i = 3; double d = 4; } } message KeyValue { string key = 1; Value value = 2; }
message Resource { repeated KeyValue attributes = 1; } message Scope { string name = 1; } message Answer {}\n${body}`
const METRICS = proto('metrics', `message Request { repeated ResourceMetrics resources = 1; } message ResourceMetrics { Resource resource = 1; repeated ScopeMetrics scopes = 2; }
message ScopeMetrics { Scope scope = 1; repeated Metric items = 2; }
message Metric { string name = 1; string description = 2; string unit = 3; oneof data { Points gauge = 5; Points sum = 7; Times histogram = 9; } }
message Points { repeated Point points = 1; int32 temporality = 2; bool monotonic = 3; } message Point { fixed64 start = 2; fixed64 time = 3; oneof value { double d = 4; sfixed64 i = 6; } repeated KeyValue attributes = 7; }
message Times { repeated Time points = 1; int32 temporality = 2; } message Time { fixed64 start = 2; fixed64 time = 3; fixed64 count = 4; double sum = 5; repeated fixed64 buckets = 6; repeated double bounds = 7; repeated KeyValue attributes = 9; }
service MetricsService { rpc Export(Request) returns (Answer); }`)
const TRACES = proto('trace', `message Request { repeated ResourceSpans resources = 1; } message ResourceSpans { Resource resource = 1; repeated ScopeSpans scopes = 2; }
message ScopeSpans { Scope scope = 1; repeated Span items = 2; } message Link { bytes trace = 1; bytes span = 2; } message Status { string message = 2; int32 code = 3; }
message Span { bytes trace = 1; bytes id = 2; bytes parent = 4; string name = 5; int32 kind = 6; fixed64 start = 7; fixed64 end = 8; repeated KeyValue attributes = 9; repeated Link links = 13; Status status = 15; }
service TraceService { rpc Export(Request) returns (Answer); }`)
const options = { longs: Number, bytes: 'hex', defaults: true, arrays: true, oneofs: true }
const flat = list => Object.fromEntries(list.map(a => [a.key, a.value[a.value.value]]))

/** Keeps the last value of every metric, and all spans. */
function collector () {
  const c = { calls: 0, metrics: {}, spans: [], headers: [], resource: null, gzip: [], paths: new Set() }
  c.take = (path, message, headers) => {
    c.calls++; c.paths.add(path); c.headers.push(headers)
    for (const r of message.resources) {
      c.resource = flat(r.resource.attributes)
      for (const s of r.scopes) for (const x of s.items) {
        if (x.id !== undefined) { c.spans.push({ ...x, scope: s.scope.name, attributes: flat(x.attributes), ms: (x.end - x.start) / 1e6 }); continue }
        const d = x[x.data]; c.metrics[x.name] = { scope: s.scope.name, unit: x.unit, type: x.data, monotonic: d.monotonic, temporality: d.temporality, points: d.points.map(p => ({ ...p, value: p[p.value], labels: flat(p.attributes) })) }
      }
    }
  }
  /** The sum of a metric's points that have these labels. */
  c.sum = (name, labels = {}) => (c.metrics[name]?.points ?? []).filter(p => Object.entries(labels).every(([k, v]) => p.labels[k] === v)).reduce((n, p) => n + (p.count ?? p.value), 0)
  return c
}
async function listen (kind, port, tls) {
  const c = collector()
  if (kind === 'grpc') {
    const s = new grpc.Server(); const hex = o => { for (const k in o) { if (Buffer.isBuffer(o[k])) o[k] = o[k].toString('hex'); else if (o[k] && typeof o[k] === 'object') hex(o[k]) } return o }
    for (const [name, text, service] of [['metrics', METRICS, 'MetricsService'], ['trace', TRACES, 'TraceService']]) {
      const file = `${dir}/${name}-${port}.proto`; fs.writeFileSync(file, text)
      const def = loader.loadSync(file, { ...options, bytes: Buffer })[`opentelemetry.proto.collector.${name}.v1.${service}`]
      s.addService(def, { Export: (call, done) => { c.take(name, hex(call.request), call.metadata.getMap()); done(null, {}) } })
    }
    await new Promise((res, rej) => s.bindAsync(`127.0.0.1:${port}`, tls ? grpc.ServerCredentials.createSsl(null, [{ private_key: tls.key, cert_chain: tls.cert }]) : grpc.ServerCredentials.createInsecure(), e => e ? rej(e) : res()))
  } else {
    const types = { '/v1/metrics': protobuf.parse(METRICS).root.lookupType('Request'), '/v1/traces': protobuf.parse(TRACES).root.lookupType('Request') }
    const s = (tls ? require('https') : http).createServer({ ...tls }, (q, r) => { const b = []; q.on('data', d => b.push(d)); q.on('end', () => {
      let body = Buffer.concat(b); c.gzip.push(q.headers['content-encoding']); if (q.headers['content-encoding'] === 'gzip') body = zlib.gunzipSync(body)
      const t = types[q.url]; const m = t.toObject(t.decode(body), { ...options, bytes: Array }); const hex = o => { for (const k of ['trace', 'id', 'parent', 'span']) if (Array.isArray(o[k])) o[k] = Buffer.from(o[k]).toString('hex') }
      if (q.url === '/v1/traces') for (const x of m.resources) for (const y of x.scopes) for (const z of y.items) { hex(z); z.links.forEach(hex) }
      c.take(q.url, m, q.headers); r.setHeader('content-type', 'application/x-protobuf').end()
    }) })
    await new Promise((res, rej) => { s.on('error', rej); s.listen(port, '127.0.0.1', res) })
  }
  return c
}
function start (name, port, env, tls) {
  const file = `${dir}/${name}.yml`
  fs.writeFileSync(file, `config:\n  bind: 127.0.0.1:${port}\n  onlineMode: true\n  forceKeyAuthentication: false\n  quota: {connections: {enabled: false}, logins: {enabled: false}}\n  servers: {a: 127.0.0.1:${port + 1}}\n  try: [a]\n  auth: {sessionServerUrl: 'http://127.0.0.1:${port + 2}/hasJoined'}\napi: {enabled: true, bind: '127.0.0.1:${port + 3}'}\n`)
  const clean = Object.fromEntries(Object.entries(process.env).filter(([k]) => !k.startsWith('OTEL_')))
  const g = { out: '', code: null }; const [bin, ...args] = tls ? trusting(gate, file) : [gate, file]; g.proc = spawn(bin, args, { windowsHide: true, env: { ...clean, ...Object.fromEntries(Object.entries(env).map(([k, v]) => ['OTEL_' + k, v])) } }); kids.push(g.proc)
  g.proc.stderr.on('data', d => { g.out += d }); g.proc.on('exit', c => { g.code = c ?? 'killed' }); return g
}
/** A certificate that only a gate started by `trusting` trusts, or nothing where that is impossible. */
const ROOTS = '/etc/ssl/certs/ca-certificates.crt'; const trusting = (...cmd) => ['unshare', '-rm', 'sh', '-c', `mount --bind ${dir}/ca.pem ${ROOTS} && exec "$@"`, 'sh', ...cmd]
function authority () {
  if (process.platform !== 'linux' || !fs.existsSync(ROOTS)) return
  const ssl = (...a) => execFileSync('openssl', a, { cwd: dir, stdio: 'pipe' }); const key = ['-newkey', 'rsa:2048', '-nodes']
  ssl('req', '-x509', ...key, '-days', '2', '-subj', '/CN=Test', '-keyout', 'ca.key', '-out', 'ca.pem')
  ssl('req', ...key, '-subj', '/CN=localhost', '-keyout', 'key.pem', '-out', 'request.pem'); fs.writeFileSync(`${dir}/san`, 'subjectAltName=DNS:localhost\nbasicConstraints=CA:FALSE\n')
  ssl('x509', '-req', '-in', 'request.pem', '-CA', 'ca.pem', '-CAkey', 'ca.key', '-days', '2', '-extfile', 'san', '-out', 'cert.pem')
  const [bin, ...args] = trusting('true'); if (spawnSync(bin, args).status === 0) return { key: fs.readFileSync(`${dir}/key.pem`), cert: fs.readFileSync(`${dir}/cert.pem`) }
}
/** A server, a session server and a player who joins, looks around and leaves. */
async function play (g, port) {
  const joined = {}
  http.createServer((q, r) => { const u = new URL(q.url, 'http://x'); let b = ''; q.on('data', d => { b += d }); q.on('end', () => {
    if (u.pathname.endsWith('/join')) { joined[JSON.parse(b).serverId] = true; r.writeHead(204).end() } else if (joined[u.searchParams.get('serverId')]) r.setHeader('content-type', 'application/json').end(JSON.stringify({ id: ID, name: 'Notch', properties: [] })); else r.writeHead(204).end()
  }) }).listen(port + 2, '127.0.0.1')
  const s = mc.createServer({ 'online-mode': false, port: port + 1, host: '127.0.0.1', version, registryCodec: data.registryCodec, hideErrors: true })
  s.on('playerJoin', c => { c.on('error', () => {}); c.write('login', { ...data.loginPacket, enforceSecureChat: false, entityId: 5 }) })
  await until('listening', () => g.out.includes('listening') && /answering/.test(g.out))
  await mc.ping({ host: '127.0.0.1', port, version })
  const c = mc.createClient({ host: '127.0.0.1', port, version, username: 'Notch', auth: (cl, o) => { cl.session = { accessToken: 'x', selectedProfile: { id: ID, name: 'Notch' } }; cl.username = 'Notch'; o.accessToken = 'x'; o.haveCredentials = true; cl.emit('session', cl.session); o.connect(cl) }, sessionServer: `http://127.0.0.1:${port + 2}` })
  c.on('error', e => { c.failed = e }); let play = false; c.on('login', () => { play = true }); await until('join', () => play || c.failed); need('joined', !c.failed, String(c.failed))
  const call = (name, q) => fetch(`http://127.0.0.1:${port + 3}/minekube.gate.v1.GateService/${name}`, { method: 'POST', headers: { 'content-type': 'application/json', traceparent: `00-${TRACE}-b7ad6b7169203331-01` }, body: JSON.stringify(q) })
  need('call', (await call('GetPlayer', { username: 'Notch' })).status === 200); need('failed call', (await call('GetPlayer', { username: 'x' })).status === 404)
  return c
}

async function collected (kind, port, tls) {
  const col = await listen(kind, port + 4, tls)
  const env = { METRICS_ENABLED: 'true', TRACES_ENABLED: 'true', EXPORTER_OTLP_ENDPOINT: tls ? `https://localhost:${port + 4}` : `http://127.0.0.1:${port + 4}`, EXPORTER_OTLP_INSECURE: String(!tls), EXPORTER_OTLP_HEADERS: 'x-key=secret', EXPORTER_OTLP_METRICS_PERIOD: '1s', RESOURCE_ATTRIBUTES: 'zone=eu', ...kind === 'http' ? { EXPORTER_OTLP_PROTOCOL: 'http/protobuf', SERVICE_NAME: 'mine' } : {} }
  const g = start(kind + (tls ? '-tls' : ''), port, env, tls)
  try {
    const c = await play(g, port); const J = { protocol: 'java' }
    const active = labels => col.sum('gate_active_connections', labels)
    await until('player counted', () => col.sum('gate.player_count') === 1 && active({ connection_kind: 'gameplay', stage: 'play' }) === 1)
    need('one server', col.sum('gate.registered_servers') === 1); for (const n of ['', '_limit']) need('no ViaLite', col.metrics['gate.vialite_dynamic_backend' + (n || 's')].points[0].value === 0); need('nobody else', active() === 1, col.metrics.gate_active_connections)
    c.end(); await until('player gone', () => col.sum('gate.player_count') === 0 && active() === 0)
    const events = l => col.sum('gate_connection_events_total', { ...J, ...l })
    need('ping', events({ connection_kind: 'status', stage: 'closed', outcome: 'closed' }) === 1, col.metrics.gate_connection_events_total.points.map(p => p.labels))
    need('play', events({ connection_kind: 'gameplay', stage: 'play', outcome: 'success' }) === 1); need('auth', events({ stage: 'auth', outcome: 'unknown' }) === 1); need('accepted', events({ stage: 'accepted' }) === 2)
    for (const direction of ['rx', 'tx']) need('bytes ' + direction, col.sum('gate_network_bytes_total', { boundary: 'client_edge', direction, connection_kind: 'login' }) > 0, col.metrics.gate_network_bytes_total)
    need('durations', col.sum('gate_connection_duration_seconds') === 2 && col.sum('gate_connection_duration_seconds', { connection_kind: 'gameplay', outcome: 'closed' }) === 1)
    const M = col.metrics; const kindOf = n => [M[n].type, M[n].unit, M[n].monotonic ?? null, M[n].scope].join()
    need('kinds', kindOf('gate_connection_events_total') === 'sum,1,true,java/proxy' && kindOf('gate_active_connections') === 'sum,1,false,java/proxy' && kindOf('gate_network_bytes_total') === 'sum,By,true,java/proxy' && M.gate_connection_duration_seconds.type === 'histogram' && M['gate.player_count'].type === 'gauge', Object.keys(M).map(kindOf))
    if (process.platform === 'linux') need('process', M['process.memory.usage'].points[0].value > 1e6 && M['process.cpu.time'].type === 'sum' && M['process.cpu.time'].points[0].value >= 0, M['process.memory.usage'])
    need('cumulative', Object.values(M).every(m => m.type === 'gauge' || m.temporality === 2)); const d = M.gate_connection_duration_seconds.points[0]; need('buckets', d.buckets.length === 16 && d.bounds.length === 15 && d.buckets.reduce((a, b) => a + b) === d.count, d)
    const rpc = M['rpc.server.call.duration'].points; need('calls', rpc.length === 2 && rpc.every(p => p.labels['rpc.method'] === 'minekube.gate.v1.GateService/GetPlayer' && p.labels['rpc.system.name'] === 'connectrpc') && rpc.find(p => p.labels['error.type'] === 'NOT_FOUND')?.count === 1, rpc)
    need('no names in metrics', !/Notch|127\.0\.0\.1|069a79f4/.test(JSON.stringify(M)))
    need('resource', col.resource['service.name'] === (kind === 'http' ? 'mine' : 'gate') && col.resource['service.version'] && col.resource['host.name'] && col.resource.zone === 'eu', col.resource)
    // What is left comes at the end.
    need('running', !col.spans.some(s => s.name === 'Proxy.Start')); end(g.proc); await until('stopped', () => g.code !== null); need('exit code', g.code === 0, g.out)
    const S = n => col.spans.filter(s => s.name === n); const [root] = S('gate.Start'); const [proxy] = S('Proxy.Start')
    need('run spans', S('gate.Start').length === 1 && !root.parent && root.scope === 'gate' && proxy.parent === root.id && proxy.trace === root.trace && proxy.scope === 'java/proxy', [root, proxy])
    const conns = S('HandleConn'); need('connections', conns.length === 2 && conns.every(s => s.parent === proxy.id && s.trace === root.trace && s.attributes['remote.host'] === '127.0.0.1' && s.attributes['local.addr'] === (process.platform === 'win32' ? '' : `127.0.0.1:${port}`)), conns)
    const [auth] = S('AuthenticateJoin'); const player = conns.find(s => s.id === auth?.parent); need('AuthenticateJoin', S('AuthenticateJoin').length === 1 && player && auth.scope === 'java/auth' && auth.attributes['user.name'] === 'Notch' && auth.attributes['server.id'], auth)
    const [dial] = S('serverConnection.dial'); need('dial', S('serverConnection.dial').length === 1 && dial.parent === player.id && dial.attributes['server.name'] === 'a' && dial.attributes['server.addr'] === `127.0.0.1:${port + 1}`, dial)
    const reads = S('startReadLoop'); need('read loops', reads.length === 3 && reads.every(s => s.scope === 'netmc' && s.attributes['net.transport'] === 'tcp' && s.attributes['net.bytes_read'] > 0) && reads.filter(s => !s.parent && s.trace !== root.trace).length === 1, reads)
    const calls = S('minekube.gate.v1.GateService/GetPlayer'); need('call spans', calls.length === 2 && calls.every(s => s.kind === 2 && !s.parent && s.trace !== TRACE && s.links.length === 1 && s.links[0].trace === TRACE && !s.status?.code), calls)
    need('times', col.spans.every(s => s.ms >= 0 && s.ms < 60000 && Math.abs(s.end / 1e6 - Date.now()) < 60000)); need('one id each', new Set(col.spans.map(s => s.id)).size === col.spans.length)
    need('headers', col.headers.every(h => h['x-key'] === 'secret')); need('paths', col.paths.size === 2, [...col.paths]); if (kind === 'http') need('gzip', col.gzip.every(z => z === 'gzip'), col.gzip)
    need('no complaint', !g.out.includes('cannot send'), g.out)
  } catch (e) { throw new Error(`${kind}${tls ? ' over TLS' : ''}: ${e.message}\n${g.out.slice(-1500)}`) }
}
async function silent (port) {
  const col = await listen('http', port + 4)
  const g = start('off', port, { EXPORTER_OTLP_ENDPOINT: `http://127.0.0.1:${port + 4}`, EXPORTER_OTLP_INSECURE: 'true', EXPORTER_OTLP_PROTOCOL: 'http/protobuf', EXPORTER_OTLP_METRICS_PERIOD: '200ms' })
  const c = await play(g, port); await sleep(1000); c.end(); end(g.proc); await until('stopped', () => g.code !== null)
  need('nothing sent', col.calls === 0 && g.code === 0 && !g.out.includes('OpenTelemetry'), g.out)
}
/** Nobody listens at the collector's address: the proxy carries on and still stops. */
async function alone (port) {
  const wrong = start('wrong', port, { METRICS_ENABLED: 'true', EXPORTER_OTLP_PROTOCOL: 'http/json' }); await until('refused', () => wrong.code !== null)
  need('wrong variable', wrong.code === 1 && wrong.out.includes('http/json is currently unsupported'), wrong.out)
  const g = start('alone', port, { METRICS_ENABLED: 'true', TRACES_ENABLED: 'true', EXPORTER_OTLP_ENDPOINT: 'http://127.0.0.1:1', EXPORTER_OTLP_INSECURE: 'true', EXPORTER_OTLP_METRICS_PERIOD: '300ms' })
  const c = await play(g, port); await until('complaint', () => g.out.includes('cannot send telemetry to 127.0.0.1:1')); need('player stays', !c.ended && !c.failed); c.end()
  end(g.proc); await until('stopped', () => g.code !== null); need('still stops', g.code === 0, g.out)
}
/** Without the certificate of whoever signed for the collector, nothing is sent. */
async function untrusted (port, tls) {
  const col = await listen('grpc', port + 4, tls); const g = start('untrusted', port, { METRICS_ENABLED: 'true', EXPORTER_OTLP_ENDPOINT: `https://localhost:${port + 4}`, EXPORTER_OTLP_METRICS_PERIOD: '300ms' })
  await until('complaint', () => g.out.includes(`cannot send telemetry to localhost:${port + 4}`)); need('nothing sent', col.calls === 0)
}
setTimeout(() => { console.log('FAIL telemetry: timeout'); stop(1) }, 60000)
const base = +b0
const tls = authority(); if (!tls) console.log('ok no TLS here: this system does not let a test choose whom to trust')
Promise.all([...(tls ? [collected('grpc', base + 20, tls), collected('http', base + 25, tls), untrusted(base + 30, tls)] : []), collected('grpc', base), collected('http', base + 5), silent(base + 10), alone(base + 15)])
  .then(() => { console.log(`PASS telemetry (${steps} checks)`); stop(0) }, e => { console.log('FAIL telemetry ' + e.message); stop(1) })
