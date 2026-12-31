// node connect.js GATE PORT : players who come through the tunnels of a Connect network, which this script plays
const mc = require('minecraft-protocol'); const fs = require('fs'); const net = require('net'); const http = require('http'); const crypto = require('crypto'); const { spawn } = require('child_process'); const end = require('./end')
const [gate, base] = [process.argv[2], +process.argv[3]]; const dir = `${__dirname}/run/connect-${base}`; fs.rmSync(dir, { recursive: true, force: true }); fs.mkdirSync(dir, { recursive: true })
const version = '1.21.4', data = require('minecraft-data')(version); let proc, out = '', house
const done = (code, m) => { console.log(m); proc?.kill('SIGKILL'); house?.kill('SIGKILL'); process.exit(code) }
const fail = m => done(1, `FAIL connect: ${m}\n   ${out.trim().split('\n').slice(-10).join('\n   ')}`)
const until = async (what, f, ms = 8000) => { const t = Date.now(); while (!f()) { if (Date.now() - t > ms) fail('timeout: ' + what); await new Promise(r => setTimeout(r, 10)) } }
setTimeout(() => fail('timeout'), 60000)

// protobuf: a field with bytes, text or a number
const varint = n => { const o = []; n = BigInt(n); while (n > 127n) { o.push(Number(n & 127n) | 128); n >>= 7n } o.push(Number(n)); return Buffer.from(o) }
const field = (id, v) => typeof v === 'number' ? Buffer.concat([varint(id << 3), varint(v)]) : Buffer.concat([varint(id << 3 | 2), varint(Buffer.byteLength(v)), Buffer.from(v)])
const read = b => { const o = {}; let i = 0; const num = () => { let n = 0, s = 0; for (;;) { const x = b[i++]; n += (x & 127) * 2 ** s; s += 7; if (x < 128) return n } }; while (i < b.length) { const t = num(); if (t & 7) { const n = num(); o[t >> 3] = b.subarray(i, i += n) } else o[t >> 3] = num() } return o }

// the server side of a WebSocket
const frame = (op, d) => Buffer.concat([d.length < 126 ? Buffer.from([128 | op, d.length]) : d.length < 65536 ? Buffer.from([128 | op, 126, d.length >> 8, d.length & 255]) : Buffer.concat([Buffer.from([128 | op, 127, 0, 0, 0, 0]), (() => { const b = Buffer.alloc(4); b.writeUInt32BE(d.length); return b })()]), d])
const accept = (req, sock, on) => {
  sock.write(`HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: ${crypto.createHash('sha1').update(req.headers['sec-websocket-key'] + '258EAFA5-E914-47DA-95CA-C5AB0DC85B11').digest('base64')}\r\n\r\n`)
  let rx = Buffer.alloc(0)
  sock.on('data', d => {
    rx = Buffer.concat([rx, d])
    for (;;) {
      if (rx.length < 2) return; let n = rx[1] & 127, at = 2
      if (n === 126) { if (rx.length < 4) return; n = rx.readUInt16BE(2); at = 4 } else if (n === 127) { if (rx.length < 10) return; n = Number(rx.readBigUInt64BE(2)); at = 10 }
      if (!(rx[1] & 128)) fail('unmasked frame'); if (rx.length < at + 4 + n) return
      const key = rx.subarray(at, at + 4), p = Buffer.from(rx.subarray(at + 4, at + 4 + n)); for (let i = 0; i < n; i++) p[i] ^= key[i & 3]
      const op = rx[0] & 15; rx = rx.subarray(at + 4 + n)
      if (op === 8) { on.closed = 1; sock.end(frame(8, p)); return } if (op === 10) on.pong?.(p); if (op === 2) on.data(p)
    }
  }); sock.on('error', () => {}); return { send: d => sock.write(frame(2, d)), ping: d => sock.write(frame(9, d)), close: () => sock.end(frame(8, Buffer.from([3, 232]))), sock }
}

// the network: /watch and /tunnel, and a port for players
let watch; const watches = [], waiting = {}, rejected = {}, ends = {}; let refuse = 0, next = 0
const network = http.createServer(); network.on('upgrade', (req, sock) => {
  if (req.url === '/watch') {
    watches.push({ headers: req.headers, at: Date.now() })
    if (refuse) { refuse--; sock.end('HTTP/1.1 401 Unauthorized\r\nContent-Length: 0\r\n\r\n'); return }
    const on = { data: d => { const r = read(read(d)[1]); const s = read(r[2]); rejected[r[1]] = s[2].toString() }, pong: p => { on.ponged = p.toString() } }
    watch = accept(req, sock, on); watch.on = on; return
  }
  const id = req.headers['connect-session'], w = waiting[id]; if (!w) { sock.end('HTTP/1.1 404 Not Found\r\nContent-Length: 0\r\n\r\n'); return }
  const on = { data: d => { if (!w.write(d)) { sock.pause(); w.once('drain', () => sock.resume()) } } }; const t = accept(req, sock, on); ends[id] = on
  w.on('data', d => { if (!t.sock.write(frame(2, d))) { w.pause(); t.sock.once('drain', () => w.resume()) } }); w.on('close', () => t.close()); sock.on('close', () => w.end())
}); network.listen(base + 2, '127.0.0.1')
const UUID = '069a79f4-44e9-4726-a5be-fca90e38aaf5'
const session = (id, o = {}) => Buffer.concat([field(1, id), field(2, o.tunnel ?? `ws://127.0.0.1:${base + 2}/tunnel`), field(3, Buffer.concat([o.name === '' ? Buffer.alloc(0) : field(1, Buffer.concat([field(1, UUID), field(2, o.name ?? 'Ann'), field(3, Buffer.concat([field(1, 'textures'), field(2, 'dGV4'), field(3, 'c2ln')]))])), field(2, o.addr ?? '10.1.2.3:4567')])), ...(o.passthrough ? [field(4, field(1, 1))] : [])])
const propose = (id, o) => watch.send(field(1, session(id, o)))
let options = {}; net.createServer(c => { c.on('error', () => {}); const id = 's' + ++next; waiting[id] = c; c.id = id; propose(id, options) }).listen(base + 3, '127.0.0.1')

// a server that tells who joined and sends back what it gets
const s = mc.createServer({ 'online-mode': false, port: base + 1, host: '127.0.0.1', version, registryCodec: data.loginPacket?.dimensionCodec, hideErrors: true }); let host, peer
s.on('connection', c => c.on('set_protocol', p => { host = p.serverHost }))
s.on('playerJoin', c => { peer = c; c.on('error', () => {}); c.write('login', { ...data.loginPacket, entityId: 1, enforceSecureChat: false }); c.on('custom_payload', p => { if (p.channel === 'test:up') c.write('custom_payload', { channel: 'test:down', data: p.data }) }) })
const join = (port, username = 'Ann') => { const c = mc.createClient({ host: '127.0.0.1', port, version, username, auth: 'offline', hideErrors: true }); c.on('error', () => {}); c.on('login', () => { c.joined = 1 }); for (const e of ['disconnect', 'kick_disconnect']) c.on(e, d => { c.why = JSON.stringify(d) }); c.on('end', () => { c.gone = 1 }); return c }
const start = async (name, root, extra, env = {}) => {
  if (proc) { const p = proc; p.kill('SIGKILL'); await until('old gate ends', () => p.signalCode) } out = ''; watch = null; await until('network', () => network.listening)
  fs.writeFileSync(`${dir}/${name}.yml`, `config:\n  bind: 127.0.0.1:${base}\n  servers: {a: 127.0.0.1:${base + 1}}\n  try: [a]\n  shutdownReason: "see you soon"\n  quota: {connections: {enabled: false}, logins: {enabled: false}}\n${extra}connect:\n  enabled: true\n  name: test-endpoint\n  watchServiceAddr: ws://127.0.0.1:${base + 2}/watch\n  tokenFilePath: ${dir}/token.json\n${root}`)
  proc = spawn(gate, [`${dir}/${name}.yml`], { windowsHide: true, env: { ...process.env, CONNECT_TOKEN: '', ...env } }); proc.stderr.on('data', d => { out += d }); await until('watch', () => watch); await until('listening', () => /listening/.test(out))
}
;(async () => {
  // online mode: the network says who the player is
  await start('online', '  allowOfflineModePlayers: true\n', '  onlineMode: true\n')
  const h = watches[0].headers, token = JSON.parse(fs.readFileSync(`${dir}/token.json`)).token
  if (!/^T-\w{20}$/.test(token) || h.authorization !== 'Bearer ' + token || h['connect-endpoint'] !== 'test-endpoint' || h['connect-connector'] !== 'gate' || h['connect-endpoint-offline-mode'] !== 'true' || h['connect-capabilities']) fail('headers ' + JSON.stringify(h))
  const st = await mc.ping({ host: '127.0.0.1', port: base + 3, version }); if (st.players?.max !== 1000) fail('status ' + JSON.stringify(st))
  const c = join(base + 3); await until('join', () => c.joined || c.why); if (c.why) fail('refused: ' + c.why)
  const f = host.split('\0'); if (f[1] !== '10.1.2.3' || f[2] !== UUID.replace(/-/g, '') || !f[3].includes('"textures"')) fail('forwarded ' + JSON.stringify(host))
  console.log('ok a player joins through a tunnel')

  // much data down while the client does not read, and data up
  const down = crypto.createHash('md5'), down2 = crypto.createHash('md5'); let got = 0, up = ''
  c.on('custom_payload', p => { if (p.channel === 'test:big') { down2.update(p.data); got++ } if (p.channel === 'test:down') up = p.data.toString('hex') })
  c.socket.pause(); for (let i = 0; i < 60; i++) { const b = crypto.randomBytes(500000); down.update(b); peer.write('custom_payload', { channel: 'test:big', data: b }) }
  await new Promise(r => setTimeout(r, 300)); c.socket.resume(); await until('30 MB', () => got === 60, 20000); if (down.digest('hex') !== down2.digest('hex')) fail('data changed on the way')
  const b = crypto.randomBytes(30000); c.write('custom_payload', { channel: 'test:up', data: b }); await until('echo', () => up); if (up !== b.toString('hex')) fail('data changed on the way up')
  console.log('ok data in both directions')
  watch.ping(Buffer.from('hi')); await until('pong', () => watch.on.ponged === 'hi')

  // refusals
  for (const [id, o, why] of [['r1', { addr: '' }, 'InvalidArgument.*missing player address'], ['r2', { tunnel: '' }, 'InvalidArgument.*missing tunnel'], ['r3', { name: '' }, 'InvalidArgument.*missing username'], ['r4', { tunnel: `ws://127.0.0.1:${base + 9}/` }, 'Aborted.*could not connect'], ['r5', {}, 'Aborted.*404']]) {
    propose(id, o); await until('rejection of ' + id, () => rejected[id]); if (!new RegExp(why).test(rejected[id])) fail(`${id}: ${rejected[id]}`)
  }
  if (/Ann|10\.1\.2\.3/.test(out.split('\n').filter(l => /proposal|tunnel/.test(l)).join())) fail('the log names a player')
  console.log('ok refusals')

  // the watch connection ends, the player stays
  const n = watches.length, t = Date.now(); watch.close(); await until('reconnect', () => watches.length > n, 12000)
  const pause = Date.now() - t; if (pause < 3900 || pause > 8000) fail(`came back after ${pause} ms`); if (watches[n].headers.authorization !== 'Bearer ' + token) fail('another token')
  if (c.gone) fail('the player left with the watch connection')
  const id = 's' + next; c.end(); await until('tunnel closes', () => ends[id].closed)
  console.log(`ok reconnects after ${pause} ms`)

  // a clean end reaches the player
  const d = join(base + 3); await until('second join', () => d.joined); end(proc); await until('goodbye', () => d.gone); if (!d.why?.includes('see you soon')) fail('kicked with ' + d.why)
  await until('exit', () => proc.exitCode !== null); if (proc.exitCode) fail('exit ' + proc.exitCode); proc = null
  console.log('ok a clean end')

  // names reserved for tunnels, a token from the environment, and only players who prove themselves
  refuse = 1
  await start('offline', '  enforcePassthrough: true\n', '  onlineMode: false\n  offlineModeUsernameBlacklist: [Ann]\n  offlineModeUsernameBlacklistScope: connect\n  offlineModeUsernameBlacklistReason: Not you\n', { CONNECT_TOKEN: 'secret' })
  if (!/status 401.*retryAfter=[456]s/.test(out)) fail('no pause after 401'); if (watches.at(-1).headers.authorization !== 'Bearer secret') fail('CONNECT_TOKEN'); if (watches.at(-1).headers['connect-endpoint-offline-mode']) fail('offline mode header')
  const own = join(base); await until('own port', () => own.joined || own.why); if (own.why) fail('own port: ' + own.why); own.end()
  propose('p1', {}); await until('pass-through', () => rejected.p1); if (!/Unauthenticated.*pass-through/.test(rejected.p1)) fail(rejected.p1)
  options = { passthrough: true }; const e = join(base + 3); await until('reserved', () => e.why || e.joined); if (!e.why?.includes('Not you')) fail('reserved name: ' + e.why)
  const g = join(base + 3, 'Bob'); await until('Bob', () => g.joined || g.why); if (g.why) fail('Bob: ' + g.why); if (host.split('\0')[1] !== '10.1.2.3') fail('address ' + host)
  console.log('ok reserved names and pass-through')

  // a network of one's own: another proxy watches this one and becomes its server
  await start('own', `  service: {enabled: true, addr: 127.0.0.1:${base + 5}, publicTunnelServiceAddr: ws://127.0.0.1:${base + 5}/tunnel}\n`, '  onlineMode: false\n')
  const ask = (path, headers = {}) => new Promise(done => http.get({ host: '127.0.0.1', port: base + 5, path, headers, agent: false }, r => { let b = ''; r.on('data', d => { b += d }); r.on('end', () => done(`${r.statusCode} ${b.trim()}`)) }).on('error', e => done(String(e))))
  for (const [path, headers, want] of [['/watch', {}, '400 missing request connect-endpoint header'], ['/tunnel', {}, '400 missing request connect-session header'], ['/', {}, '404 404 page not found'], ['/watch', { 'connect-endpoint': 'x' }, '426 this is a WebSocket']]) { const got = await ask(path, headers); if (got !== want) fail(`${path}: ${got}`) }
  const s2 = mc.createServer({ 'online-mode': false, port: base + 7, host: '127.0.0.1', version, registryCodec: data.loginPacket?.dimensionCodec, hideErrors: true }); let guests = 0, seen
  s2.on('connection', c => c.on('set_protocol', p => { seen = p.serverHost.split('\0') })); s2.on('playerJoin', c => { guests++; c.on('error', () => {}); c.write('login', { ...data.loginPacket, entityId: 1, enforceSecureChat: false }) })
  const open = async more => {
    if (house) { const h = house; end(h); await until('house ends', () => h.exitCode !== null); await until('house left', () => /endpoint left/.test(out)) } out = ''
    fs.writeFileSync(`${dir}/house.yml`, `config:\n  bind: 127.0.0.1:${base + 6}\n  onlineMode: true\n  servers: {b: 127.0.0.1:${base + 7}}\n  try: [b]\n  quota: {connections: {enabled: false}, logins: {enabled: false}}\nconnect:\n  enabled: true\n  name: house\n  watchServiceAddr: ws://127.0.0.1:${base + 5}/watch\n  tokenFilePath: ${dir}/house.json\n${more}`)
    house = spawn(gate, [`${dir}/house.yml`], { windowsHide: true }); let log = ''; house.stderr.on('data', d => { log += d }); house.log = () => log; await until('house registers', () => /endpoint registered/.test(out))
  }
  await open('')
  const v = join(base, 'Cid'); await until('lobby', () => v.joined || v.why); if (v.why) fail('lobby: ' + v.why)
  const say = []; v.on('systemChat', m => say.push(m.formattedMessage)); const go = () => v.write('chat_command', { command: 'server house' })
  go(); await until('house', () => guests, 5000); if (seen[1] !== '127.0.0.1' || seen.length < 4 || !/established tunnel/.test(house.log())) fail('through the house: ' + seen)
  await new Promise(r => setTimeout(r, 300)); if (v.gone) fail('left: ' + v.why)
  v.end(); await open('  enforcePassthrough: true\n')
  const w = join(base, 'Dan'); await until('lobby again', () => w.joined || w.why); w.on('systemChat', m => say.push(m.formattedMessage)); w.write('chat_command', { command: 'server house' })
  await until('refused', () => /rejected by server.*pass-through/.test(out) && say.some(m => /house/.test(m) && /closed|connect/i.test(m))); if (w.gone || guests !== 1) fail('after a refusal: ' + w.why)
  done(0, 'PASS connect')
})().catch(e => fail(e.stack))
