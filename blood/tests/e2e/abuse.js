// node abuse.js GATE PORT : what strangers send to crash the proxy, to stall it or to use it up
const mc = require('minecraft-protocol'); const fs = require('fs'); const http = require('http'); const net = require('net'); const { spawn } = require('child_process')
const [gate, base] = [process.argv[2], +process.argv[3]]; const dir = `${__dirname}/run/abuse`; fs.mkdirSync(dir, { recursive: true })
const version = '1.21.11', data = require('minecraft-data')(version), sleep = ms => new Promise(r => setTimeout(r, ms))
const common = '  onlineMode: false\n  quota: {connections: {enabled: false}, logins: {enabled: false}}\n'
fs.writeFileSync(`${dir}/classic.yml`, `config:\n  bind: 127.0.0.1:${base}\n${common}  readTimeout: 1500ms\n  servers: {a: 127.0.0.1:${base + 1}}\n  try: [a]\nhealthService: {enabled: true, bind: '127.0.0.1:${base + 2}'}\n`)
fs.writeFileSync(`${dir}/lite.yml`, `config:\n  bind: 127.0.0.1:${base + 3}\n${common}  lite:\n    enabled: true\n    routes: [{host: ['*.a.test', '*.b.*.test', '*c*d*'], backend: '127.0.0.1:${base + 1}'}, {host: 127.0.0.1, backend: '127.0.0.1:${base + 1}'}]\n`)
let out = ''; const kids = ['classic', 'lite'].map(n => { const k = spawn(gate, [`${dir}/${n}.yml`]); k.stderr.on('data', d => { out += d }); k.on('exit', (c, s) => { if (s !== 'SIGKILL') end(`FAIL abuse: ${n} ended with ${c} ${s}`, 1) }); return k })
const end = (m, c) => { console.log(m); if (c) console.log(out.split('\n').slice(-10).join('\n')); kids.forEach(k => k.kill('SIGKILL')); process.exit(c) }
setTimeout(() => end('FAIL abuse: timeout', 1), 40000)
const need = (what, ok, extra) => { if (!ok) end(`FAIL abuse: ${what} ${JSON.stringify(extra)}`, 1) }
const varint = n => { const b = []; do { b.push(n > 127 ? n & 127 | 128 : n); n >>>= 7 } while (n); return Buffer.from(b) }
const packet = (...parts) => { const b = Buffer.concat(parts); return Buffer.concat([varint(b.length), b]) }
const handshake = (host, next) => packet(varint(0), varint(data.version.version), varint(host.length), Buffer.from(host), Buffer.from([1, 2]), varint(next))
const open = port => { const c = net.connect(port, '127.0.0.1'); c.on('error', () => {}); c.on('close', () => { c.gone = Date.now() }); return c }
const ping = async port => { const t = Date.now(); await mc.ping({ host: '127.0.0.1', port, version }); return Date.now() - t }
const s = mc.createServer({ 'online-mode': false, port: base + 1, host: '127.0.0.1', version, registryCodec: data.loginPacket?.dimensionCodec, hideErrors: true })
s.on('playerJoin', c => { c.write('login', { ...data.loginPacket, entityId: 1, enforceSecureChat: false }); const t = setInterval(() => c.write('ping', { id: 1 }), 300); c.on('error', () => {}); c.on('end', () => clearInterval(t)) })
const join = name => new Promise(resolve => { const c = mc.createClient({ host: '127.0.0.1', port: base, version, username: name, auth: 'offline', hideErrors: true }); c.on('error', () => {}); c.on('end', () => { c.gone = Date.now() }); c.on('login', () => resolve(c)) })
const watch = (service, headers = {}) => new Promise(resolve => {
  const body = Buffer.concat([Buffer.from([0, 0, 0, 0, service.length + 2, 10, service.length]), Buffer.from(service)])
  const r = http.request({ agent: false, host: '127.0.0.1', port: base + 2, method: 'POST', path: '/grpc.health.v1.Health/' + (headers.call ?? 'Watch'), headers: { 'content-type': headers.call ? 'application/json' : 'application/grpc-web', 'content-length': headers.call ? 2 : body.length } }, m => { m.on('error', () => {}); m.resume(); resolve(m.statusCode) })
  r.on('error', () => resolve(0)); r.setTimeout(3000, () => resolve(-1)); r.end(headers.call ? '{}' : body)
})
;(async () => {
  while (out.split('listening on').length < 3) await sleep(20)
  // A host name as long as a packet allows, for patterns with several wildcards.
  for (let i = 0; i < 100; i++) open(base + 3).write(handshake('c'.repeat(32000) + i, 1))
  const slow = await ping(base + 3); need('long host names stall the proxy', slow < 1500, slow)
  // A packet that never ends, a byte at a time.
  const t = Date.now(), drip = open(base); drip.write(Buffer.from([0xff, 0x7f])); const timer = setInterval(() => drip.write('x'), 200)
  // A player who keeps sending whole packets stays.
  const c = await join('Regular'), names = n => Buffer.from(Array.from({ length: n }, (_, i) => 'a:' + i.toString(36)).join('\0'))
  const chat = setInterval(() => { if (!c.gone) c.write('ping_request', { id: 1n }) }, 300)
  await sleep(3500); clearInterval(timer); need('dripped bytes keep a connection', drip.gone && drip.gone - t < 3400, drip.gone - t); need('the player was dropped', !c.gone)
  // Channel names by the thousand.
  for (let i = 0; i < 60; i++) for (const channel of ['minecraft:register', 'minecraft:unregister']) c.write('custom_payload', { channel, data: names(4500) })
  const many = await ping(base); need('channel names stall the proxy', many < 1500, many); need('allowed names cost the connection', !c.gone); clearInterval(chat)
  c.write('custom_payload', { channel: 'minecraft:unregister', data: names(200000) }); for (let i = 0; i < 100 && !c.gone; i++) await sleep(20)
  need('a message above the limit is accepted', c.gone)
  // Streams do not take all connections, and a time limit may be any text.
  const all = await Promise.all(Array.from({ length: 300 }, () => watch(''))); need('streams', all.filter(x => x === 200).length === 128 && all.filter(x => x === 503).length === 172, all.reduce((a, x) => ({ ...a, [x]: (a[x] ?? 0) + 1 }), {}))
  need('health check', await watch('', { call: 'Check' }) === 200)
  const odd = open(base + 2); let said = ''; odd.on('data', d => { said += d }); odd.write('POST /grpc.health.v1.Health/Check HTTP/1.1\r\nhost: x\r\ncontent-type: application/grpc-web\r\ngrpc-timeout: 1é\r\ncontent-length: 5\r\n\r\n\0\0\0\0\0')
  for (let i = 0; i < 100 && !said; i++) await sleep(20); need('odd time limit', /grpc-status: 3/.test(said), said); need('health check', await watch('', { call: 'Check' }) === 200)
  end(`PASS abuse (slowest answers ${slow} and ${many} ms)`, 0)
})()
