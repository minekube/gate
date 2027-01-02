// node lite.js GATE BASEPORT [PART...] : Lite mode, quotas, packet limiter, PROXY protocol and writeTimeout
const net = require('net'), fs = require('fs'), crypto = require('crypto'); const { spawn, execSync } = require('child_process')
const [gate, base, ...only] = [process.argv[2], +process.argv[3], ...process.argv.slice(4)]
const DEAD = base + 99, dir = `${__dirname}/run/lite-${base}`; fs.mkdirSync(dir, { recursive: true })
const sleep = ms => new Promise(r => setTimeout(r, ms))
const WINDOWS = process.platform === 'win32', portOf = c => WINDOWS ? 0 : c.localPort // Blood does not tell a client's port on Windows
const SPARE = WINDOWS ? 10 : 0 // Windows counts more handles than sockets
const CPU = WINDOWS ? 200 : 0 // and CPU time in steps of 16 ms, over the second that measuring takes. A busy loop needs 1000 ms
const kids = []; let bad = 0, good = 0
const check = (what, ok, extra = '') => { if (ok) { good++; if (process.env.V) console.log('ok  ', what) } else { bad++; console.log('FAIL', what, typeof extra === 'string' ? extra : JSON.stringify(extra)) } return ok }
const until = async (f, ms = 8000) => { const end = Date.now() + ms; while (Date.now() < end) { const v = f(); if (v) return v; await sleep(10) } return f() }

// Protocol
const vi = n => { const o = []; n >>>= 0; do { let b = n & 127; n >>>= 7; if (n) b |= 128; o.push(b) } while (n); return Buffer.from(o) }
const str = s => { const b = Buffer.from(s); return Buffer.concat([vi(b.length), b]) }
const frame = (id, ...d) => { const b = Buffer.concat([vi(id), ...d]); return Buffer.concat([vi(b.length), b]) }
const u16 = n => Buffer.from([n >> 8, n & 255])
const hs = (host, next, proto = 47, port = 25565) => frame(0, vi(proto), str(host), u16(port), vi(next))
const login = (name = 'Tester') => frame(0, str(name))
function rvi (b, at) { let v = 0, s = 0; for (;;) { if (at >= b.length) return null; const c = b[at++]; v |= (c & 127) << s; s += 7; if (!(c & 128)) return [v >>> 0, at] } }
/** Takes one frame off the front: [id, body, rest] or null. */
function take (b) { const l = rvi(b, 0); if (!l || b.length < l[0] + l[1]) return null; const p = b.subarray(l[1], l[1] + l[0]); const i = rvi(p, 0); return [i[0], p.subarray(i[1]), b.subarray(l[1] + l[0])] }
function rstr (b) { const l = rvi(b, 0); return [b.subarray(l[1], l[1] + l[0]).toString(), b.subarray(l[1] + l[0])] }
const V2 = Buffer.from('0d0a0d0a000d0a515549540a', 'hex')
function proxyV2 (src, sport, cmd = 0x21) { const v6 = src.includes(':'); const a = v6 ? Buffer.concat([Buffer.from('20010db8000000000000000000000007', 'hex'), Buffer.alloc(16, 1)]) : Buffer.from([...src.split('.').map(Number), 127, 0, 0, 1]); const d = Buffer.concat([a, u16(sport), u16(25565)]); return Buffer.concat([V2, Buffer.from([cmd, v6 ? 0x21 : 0x11]), u16(d.length), d]) }
function readV2 (b) {
  if (b.length < 16 || b.compare(V2, 0, 12, 0, 12)) return null
  const n = b.readUInt16BE(14), d = b.subarray(16, 16 + n), v6 = b[13] === 0x21, k = v6 ? 16 : 4
  const ip = x => v6 ? x.toString('hex') : [...x].join('.')
  return { cmd: b[12], fam: b[13], src: ip(d.subarray(0, k)), dst: ip(d.subarray(k, 2 * k)), sport: d.readUInt16BE(2 * k), dport: d.readUInt16BE(2 * k + 2), rest: b.subarray(16 + n) }
}

// A gate, scripted servers and clients
async function start (port, yaml, bind = '127.0.0.1') {
  const file = `${dir}/${port}.yml`; fs.writeFileSync(file, `config:\n  bind: '${bind}:${port}'\n  onlineMode: false\n${yaml}`)
  const g = { out: '', port }; g.proc = spawn(gate, [file]); kids.push(g.proc); g.proc.stderr.on('data', d => { g.out += d })
  g.proc.on('exit', (c, s) => { if (s !== 'SIGKILL') { check(`gate on ${port} stays up`, false, `${c} ${s} ${g.out.slice(-600)}`) } })
  await until(() => g.out.includes('listening')); if (!g.out.includes('listening')) throw new Error('gate did not start: ' + g.out)
  if (WINDOWS) {
    const ask = what => +execSync(`powershell -NoProfile -Command "[int64](Get-Process -Id ${g.proc.pid}).${what}"`)
    g.fds = () => ask('HandleCount'); g.rss = () => ask('WorkingSet64') / 1048576; g.cpu = () => ask('TotalProcessorTime.TotalMilliseconds'); return g
  }
  const ps = what => execSync(`ps -o ${what}= -p ${g.proc.pid}`).toString().trim(), linux = process.platform === 'linux'
  g.fds = () => linux ? fs.readdirSync(`/proc/${g.proc.pid}/fd`).length : execSync(`lsof -nPa -iTCP -p ${g.proc.pid} | grep -c TCP`) * 1
  g.rss = () => ps('rss') / 1024
  g.cpu = () => { if (!linux) return ps('time').split(':').reduce((a, x) => a * 60 + +x, 0) * 1000; const f = fs.readFileSync(`/proc/${g.proc.pid}/stat`, 'utf8').split(') ')[1].split(' '); return (+f[11] + +f[12]) * 10 }
  return g
}
const NOQ = '  quota: {connections: {enabled: false}, logins: {enabled: false}}\n'
/** A server that answers pings with its name and hands logins to `on`. */
function serve (port, name, on, o = {}) {
  const s = net.createServer({ allowHalfOpen: true, ...o }, c => {
    s.conns++; s.live.add(c); c.on('close', () => s.live.delete(c)); c.on('error', () => {})
    let buf = Buffer.alloc(0)
    const h = d => {
      buf = Buffer.concat([buf, d]); let b = buf; const pp = readV2(b); if (pp) b = pp.rest
      const f = take(b); if (!f) return
      const [proto, at] = rvi(f[1], 0); const [host, r] = rstr(f[1].subarray(at)); const hello = { proto, host, port: r.readUInt16BE(0), next: r[2], pp, raw: buf }
      s.last = hello
      if (hello.next === 1) { if (!take(f[2])) return; s.pings++; c.off('data', h); setTimeout(() => c.write(frame(0, str(JSON.stringify({ version: { name, protocol: proto }, players: { max: 5, online: s.pings }, description: name })), Buffer.from(s.extra || []))), s.delay || 0); c.on('end', () => c.end()); return }
      c.off('data', h); s.logins++; if (on) on(c, hello, f[2]); else { c.write(Buffer.from(name)); c.on('data', () => {}); c.on('end', () => c.end()) }
    }
    c.on('data', h)
  })
  Object.assign(s, { conns: 0, logins: 0, pings: 0, live: new Set() }); s.listen(port, '127.0.0.1'); return s
}
/** A client that collects what arrives. */
function dial (port, data, o = {}) {
  const c = net.connect({ port, host: o.host || '127.0.0.1', localAddress: o.from, allowHalfOpen: true, noDelay: true }); c.got = Buffer.alloc(0)
  if (!o.quiet) c.on('data', d => { c.got = Buffer.concat([c.got, d]) }); c.on('end', () => { c.ended = Date.now(); if (!o.half) c.end() }); c.on('error', e => { c.failed = e.code }); c.on('close', () => { c.gone = Date.now() })
  if (data) c.write(data); return c
}
const over = (c, ms = 8000) => until(() => c.ended || c.gone, ms)
const status = async (port, host, o = {}) => {
  const c = dial(port, Buffer.concat([hs(host, 1, o.proto), frame(0)]), o); await until(() => take(c.got) || c.gone || c.ended, o.ms || 8000)
  const f = take(c.got); if (!f) { c.destroy(); return null }
  c.write(frame(1, Buffer.from('12345678'))); await over(c, 2000); const pong = take(take(c.got)[2]); c.destroy(); return { ...JSON.parse(rstr(f[1])[0]), pong: pong && pong[0] === 1 && pong[1].toString() === '12345678' }
}
/** Which server a login reaches. */
const join = async (port, host, o = {}) => { const c = dial(port, Buffer.concat([hs(host, 2, o.proto), login()]), o); await until(() => c.got.length || c.ended || c.gone, o.ms || 8000); const t = c.got.toString(); if (!o.keep) c.destroy(); return o.keep ? [t, c] : t }
const kick = async (port, ...parts) => { const c = dial(port); for (const p of parts) { c.write(p); await sleep(30) } const ok = await over(c); const f = take(c.got); c.destroy(); return { ok: !!ok, text: f ? f[0] + rstr(f[1])[0] : null, failed: c.failed } }

const parts = {
  async routes () {
    const p = base, S = n => base + n
    const [a, b, c] = ['a', 'b', 'c'].map((n, i) => serve(S(i + 1), n))
    const own = serve(S(4), 'own'), slow = serve(S(5), 'slow'); slow.delay = 300; own.extra = [1, 2, 3]
    const all = `['127.0.0.1:${DEAD}', '127.0.0.1:${S(1)}', '127.0.0.1:${S(2)}', '127.0.0.1:${S(3)}']`
    const r = (host, backend, more = '') => `    - {host: ${host}, backend: ${backend}${more ? ', ' + more : ''}}\n`
    const g = await start(p, NOQ + '  lite:\n    enabled: true\n    noRouteMessage: "§cNo route here"\n    noBackendMessage: Global down\n    routes:\n' +
      r('exact.test', `127.0.0.1:${S(1)}`) + r("['*.wild.test', other.test]", `'127.0.0.1:${S(2)}'`) + r("'p?.num.test'", `'127.0.0.1:${String(S(0)).slice(0, -1)}$1'`) + r("'*.name.test'", `'$1:${S(3)}'`) +
      r('dead.test', `127.0.0.1:${DEAD}`) + r('deadown.test', `127.0.0.1:${DEAD}`, 'noBackendMessage: Route down') + r('deadquiet.test', `127.0.0.1:${DEAD}`, 'noBackendMessage: ""') + r('nodns.test', 'nothing.invalid:1') +
      r('fallback.test', `127.0.0.1:${DEAD}`, 'fallback: {motd: Asleep, version: {name: old, protocol: -1}, players: {online: 1, max: 7, sample: [{name: Ann, id: 069a79f4-44e9-4726-a5be-fca90e38aaf5}]}}') +
      r('short.test', `127.0.0.1:${S(4)}`, 'cachePingTTL: 700ms') + r('never.test', `127.0.0.1:${S(4)}`, 'cachePingTTL: -1') + r('slow.test', `127.0.0.1:${S(5)}`) +
      ['sequential', 'random', 'round-robin', 'least-connections', 'lowest-latency'].map(s => r(s + '.test', all, 'strategy: ' + s)).join('') +
      r('modify.test', `localhost:${S(4)}`, 'modifyVirtualHost: true') + r('shield.test', `127.0.0.1:${S(4)}`, 'tcpShieldRealIP: true') + r('both.test', `localhost:${S(4)}`, 'realIP: true, modifyVirtualHost: true') + r('pp.test', `127.0.0.1:${S(4)}`, 'proxyProtocol: true'))
    for (const [h, want] of [['exact.test', 'a'], ['EXACT.test.', 'a'], ['x.wild.test', 'b'], ['x.y.wild.test', 'b'], ['other.test', 'b'], ['p3.num.test', 'c'], ['p1.num.test', 'a'], ['localhost.name.test', 'c'], ['exact.test\0FML2\0', 'a'], ['exact.test///1.2.3.4:5///6', 'a'], ['exact.test?_o=x%3A1', 'a']]) { const got = await join(p, h); check('route ' + JSON.stringify(h), got === want, got) }
    for (const v of [4, 47, 776, 99999]) check('route for protocol ' + v, await join(p, 'exact.test', { proto: v }) === 'a')
    const tr = dial(p, Buffer.concat([hs('exact.test', 3, 776), login()])); await until(() => tr.got.length); check('transfer passes through', tr.got.toString() === 'a' && a.last.next === 3); tr.destroy()
    // Messages
    for (const [h, want] of [['nowhere.test', 'No route here'], ['dead.test', 'Global down'], ['deadown.test', 'Route down'], ['nodns.test', 'Global down']]) {
      for (const [how, x] of [['at once', [Buffer.concat([hs(h, 2), login()])]], ['split', [hs(h, 2), login()]], ['bytes', [...Buffer.concat([hs(h, 2), login()])].map(q => Buffer.from([q])).slice(0, 60)], ['newest', [Buffer.concat([hs(h, 2, 99999), login()])]]]) { const k = await kick(p, ...x); check(`message ${h} ${how}`, k.ok && k.text && k.text[0] === '0' && k.text.includes(want), k) }
    }
    const q = await kick(p, Buffer.concat([hs('deadquiet.test', 2), login()])); check('empty route message closes silently', q.ok && q.text === null, q)
    // Status
    let s = await status(p, 'exact.test'); check('status passes through', s && s.description === 'a' && s.version.protocol === 47 && s.pong, s)
    s = await status(p, 'exact.test'); check('ping cache hit', s && s.pong && a.pings === 1, { s, pings: a.pings })
    await status(p, 'exact.test', { proto: 340 }); check('ping cache keeps versions apart', a.pings === 2)
    await status(p, 'short.test'); await status(p, 'short.test'); const n1 = own.pings; await sleep(800); await status(p, 'short.test'); check('ping cache expires', n1 === 1 && own.pings === 2, [n1, own.pings])
    await sleep(800); await status(p, 'never.test'); await status(p, 'never.test'); check('ping cache off', own.pings === 4, own.pings)
    s = await status(p, 'fallback.test'); check('fallback status', s && JSON.stringify(s.description).includes('Asleep') && s.version.name === 'old' && s.players.max === 7 && s.players.sample?.[0]?.name === 'Ann' && s.pong, s)
    s = await status(p, 'dead.test'); check('status without a server just closes', s === null, s)
    s = await status(p, 'nowhere.test'); check('status without a route just closes', s === null, s)
    const pipe = dial(p, Buffer.concat([hs('slow.test', 1), frame(0), frame(1, Buffer.from('abcdefgh'))])); await over(pipe); const f1 = take(pipe.got), f2 = f1 && take(f1[2]); check('ping sent before the answer', f1 && f1[0] === 0 && f2 && f2[0] === 1, pipe.got.toString()); pipe.destroy()
    // Strategies, each with a dead server first
    const names = async (h, n) => { const o = {}; for (let i = 0; i < n; i++) { const x = await join(p, h); o[x] = (o[x] || 0) + 1 } return o }
    let o = await names('sequential.test', 5); check('sequential', o.a === 5, o)
    o = await names('random.test', 45); check('random', o.a > 2 && o.b > 2 && o.c > 2 && o.a + o.b + o.c === 45, o)
    o = await names('round-robin.test', 24); check('round-robin', o.a + o.b + o.c === 24 && o.a && o.b && o.c, o)
    const open = []; const seen = {}; for (let i = 0; i < 9; i++) { const [x, k] = await join(p, 'least-connections.test', { keep: 1 }); open.push(k); seen[x] = (seen[x] || 0) + 1 }
    check('least-connections spreads', seen.a === 3 && seen.b === 3 && seen.c === 3, seen)
    open.forEach(k => k.destroy()); await until(() => !b.live.size); await sleep(100); const [x0, k0] = await join(p, 'least-connections.test', { keep: 1 }); const x1 = await join(p, 'least-connections.test'); check('least-connections forgets who left', x0 === 'a' && x1 === 'b', [x0, x1]); k0.destroy()
    // Earlier checks measured them without a delay, so each is measured again
    a.delay = 500; b.delay = 5; c.delay = 400; for (const h of ['exact.test', 'other.test', 'p3.num.test']) await status(p, h, { proto: 99 })
    for (let i = 0; i < 8; i++) await status(p, 'lowest-latency.test', { proto: 100 + i }); o = await names('lowest-latency.test', 5); check('lowest-latency', o.b === 5, o); a.delay = b.delay = c.delay = 0
    // Handshake changes
    await join(p, 'modify.test'); check('modifyVirtualHost', own.last.host === 'localhost' && own.last.port === 25565, own.last)
    await join(p, 'Modify.Test\0FML2\0'); check('modifyVirtualHost keeps the Forge marker', own.last.host === 'localhost\0FML2\0', own.last)
    let k = dial(p, Buffer.concat([hs('shield.test///x', 2), login()])); await until(() => k.got.length); check('tcpShieldRealIP', new RegExp(`^shield.test///x///127.0.0.1:${portOf(k)}///\\d{10}$`).test(own.last.host), own.last.host); k.destroy()
    k = dial(p, Buffer.concat([hs('shield.test///x\0FML2\0', 2), login()])); await until(() => k.got.length); check('tcpShieldRealIP with Forge', new RegExp(`^shield.test///x///127.0.0.1:${portOf(k)}///\\d{10}\0FML2\0$`).test(own.last.host), own.last.host); k.destroy()
    await join(p, 'shield.test'); check('tcpShieldRealIP only when asked for', own.last.host === 'shield.test', own.last.host)
    await join(p, 'both.test///x'); check('realIP and modifyVirtualHost', /^localhost\/\/\/x\/\/\/127/.test(own.last.host), own.last.host)
    k = dial(p, Buffer.concat([hs('pp.test', 2), login()])); await until(() => k.got.length); const pp = own.last.pp; check('proxyProtocol to the server', pp && pp.src === '127.0.0.1' && pp.dst === '127.0.0.1' && pp.sport === portOf(k) && pp.dport === S(4) && pp.cmd === 0x21, pp); k.destroy()
    s = await status(p, 'pp.test'); check('proxyProtocol with a status', s && own.last.pp && s.description === 'own', s)
    // Not one descriptor or slot may stay behind
    await sleep(2300); const before = g.fds()
    for (let round = 0; round < 10; round++) await Promise.all([...Array(60).keys()].map(async i => { const h = ['exact.test', 'dead.test', 'nowhere.test', 'round-robin.test', 'deadquiet.test'][i % 5]; if (i % 3 === 0) await status(p, h, { proto: 47 + round }); else if (i % 3 === 1) await join(p, h); else { const z = dial(p, hs(h, 2)); await sleep(i % 7); if (i & 1) z.resetAndDestroy(); else z.destroy() } }))
    const back = await until(() => g.fds() <= before + SPARE, 6000); check('no descriptors leak over 600 connections', back, `${before} -> ${g.fds()}`)
    check('every server is left alone again', await until(() => !a.live.size && !b.live.size && !c.live.size), [a, b, c].map(x => x.live.size))
    const still = await join(p, 'least-connections.test'); check('connection counts are back to zero', still === 'a', still)
    const cpu = g.cpu(); await sleep(1500); check('idle', g.cpu() - cpu <= 30 + CPU, `${g.cpu() - cpu} ms in 1.5 s`)
    ;[a, b, c, own, slow].forEach(x => x.close())
  },
  async silent () {
    const g = await start(base + 100, NOQ + `  lite:\n    enabled: true\n    routes:\n    - {host: dead.test, backend: 127.0.0.1:${DEAD}}\n`)
    for (const h of ['dead.test', 'nowhere.test']) { const k = await kick(g.port, Buffer.concat([hs(h, 2), login()])); check('no message for ' + h, k.ok && k.text === null, k) }
  },
  async pipe () {
    const p = base + 200, S = n => p + n, sum = b => crypto.createHash('md5').update(b).digest('hex')
    const MB = 1 << 20, big = crypto.randomBytes(40 * MB), want = sum(big)
    const got = {}
    const s1 = serve(S(1), 'half', (c, h, rest) => { const x = [rest]; c.on('data', d => x.push(d)); c.on('end', () => { got.half = Buffer.concat(x); setTimeout(() => c.end(big.subarray(0, 3 * MB)), 300) }) })
    const s2 = serve(S(2), 'first', (c, h, rest) => { const x = [rest]; c.end(big.subarray(0, 3 * MB)); c.on('data', d => x.push(d)); c.on('end', () => { got.first = Buffer.concat(x) }) })
    const s3 = serve(S(3), 'both', (c, h, rest) => { const m = crypto.createHash('md5'); m.update(rest.subarray(login().length)); c.on('data', d => m.update(d)); c.on('end', () => { got.up = m.digest('hex') }); c.end(big) })
    const s4 = serve(S(4), 'flood', c => { const f = () => { while (c.write(big.subarray(0, MB))); }; c.on('drain', f); f(); c.on('end', () => c.destroy()) })
    const s5 = serve(S(5), 'kick', c => { c.pause(); c.end(big.subarray(0, 2 * MB)); setTimeout(() => c.destroy(), 400) })
    const s6 = serve(S(6), 'reset', c => setTimeout(() => c.resetAndDestroy(), 100))
    const s7 = serve(S(7), 'deaf', c => { c.pause(); c.write('hello'); got.deaf = c })
    const g = await start(p, NOQ + `  writeTimeout: 1s\n  readTimeout: 2s\n  lite:\n    enabled: true\n    routes:\n` + [1, 2, 3, 4, 5, 6, 7].map(i => `    - {host: h${i}, backend: 127.0.0.1:${S(i)}}\n`).join(''))
    const hello = h => Buffer.concat([hs(h, 2), login()])
    let c = dial(p, hello('h1')); c.write('tail'); c.end(); await until(() => c.gone); check('client ends first, the answer still arrives', got.half && got.half.subarray(-4).toString() === 'tail' && sum(c.got) === sum(big.subarray(0, 3 * MB)), c.got.length)
    c = dial(p, hello('h2'), { half: 1 }); await until(() => c.ended); await sleep(200); c.end('late'); await until(() => got.first); check('server ends first, the client can go on', got.first && got.first.subarray(-4).toString() === 'late' && c.got.length === 3 * MB, c.got.length)
    // Both ways at once, with a client that reads 1 MB, then waits
    const rss = g.rss(); let peak = 0; const w = setInterval(() => { peak = Math.max(peak, g.rss()) }, WINDOWS ? 1000 : 50)
    c = dial(p, hello('h3'), { half: 1, quiet: 1 }); const m = crypto.createHash('md5'); let n = 0, lap = 0
    c.on('data', d => { m.update(d); n += d.length; if (n - lap > MB) { lap = n; c.pause(); setTimeout(() => c.resume(), 40) } }); c.end(big)
    await until(() => got.up && c.ended, 20000); clearInterval(w); check('40 MB up', got.up === want, got.up); check('40 MB down to a slow reader', m.digest('hex') === want, n); check('memory stays bounded', peak - rss < 12, `${rss} -> ${peak} MB`)
    // A client that never reads is the server's problem, as in Go, and must cost neither memory nor CPU
    const lazy = [...Array(8)].map(() => { const x = dial(p, hello('h4'), { quiet: 1 }); x.pause(); return x }); await sleep(1500); let r1, r2, used
    // The buffers may still be filling on a slow machine. An endless flood would never come to rest.
    for (let i = 0; i < 4 && !(r2 - r1 < 4 && used <= 40 + CPU); i++) { r1 = g.rss(); const u1 = g.cpu(); await sleep(2500); r2 = g.rss(); used = g.cpu() - u1 }
    check('clients that never read stay bounded', r2 - r1 < 4 && used <= 40 + CPU, `${r1} -> ${r2} MB, ${used} ms`); check('and stay connected', s4.live.size === 8, s4.live.size)
    lazy.forEach(x => x.destroy()); check('and are let go', await until(() => !s4.live.size), s4.live.size)
    c = dial(p, hello('h5')); c.write(big.subarray(0, MB)); await over(c); check('what a server sent before a reset arrives', c.got.length === 2 * MB, c.got.length)
    c = dial(p, hello('h6'), { half: 1 }); await over(c); check('a reset server ends the client', !!c.ended || !!c.gone); const u2 = g.cpu(); c.end(); await sleep(1500); check('no busy loop after a reset', g.cpu() - u2 <= 40 + CPU, `${g.cpu() - u2} ms`)
    c = dial(p, hello('h7'), { half: 1 }); await until(() => c.got.length); c.end('x'); const z = [...Array(40).keys()].map(i => { const x = dial(p, hello('h7'), { half: 1 }); x.end(big.subarray(0, (i + 8) * MB / 8)); return x }); await sleep(500); const u3 = g.cpu(); await sleep(1000); check('a half closed pipe with a deaf server is quiet', g.cpu() - u3 <= 30 + CPU, `${g.cpu() - u3} ms`)
    check('and is closed in the end', await until(() => z.some(x => x.gone || x.ended), 15000) && /h7|stopped reading/.test(g.out)); check('one with nothing left to send stays', !c.ended && !c.gone); z.push(c); z.forEach(x => x.destroy()); s7.live.forEach(x => x.destroy())
    check('nothing is left', await until(() => ![s1, s2, s3, s4, s5, s6].some(s => s.live.size)), [s1, s2, s3, s4, s5, s6].map(s => s.live.size)); [s1, s2, s3, s4, s5, s6, s7].forEach(s => s.close())
  },
  async vanish () {
    const p = base + 300; const hole = spawn('python3', ['-c', `import socket,time
s=socket.socket(); s.setsockopt(socket.SOL_SOCKET,socket.SO_REUSEADDR,1); s.bind(('127.0.0.1',${p + 1})); s.listen(${process.platform === 'linux' ? 0 : 1})
k=[socket.socket() for _ in range(4)]
for c in k: c.setblocking(False); c.connect_ex(('127.0.0.1',${p + 1}))
print('up',flush=True); time.sleep(100)`]); kids.push(hole); await new Promise(resolve => hole.stdout.once('data', resolve))
    const ok = serve(p + 2, 'ok')
    const g = await start(p, NOQ + `  connectionTimeout: 1s\n  lite:\n    enabled: true\n    noBackendMessage: Gone\n    routes:\n    - {host: hole, backend: 127.0.0.1:${p + 1}}\n    - {host: next, backend: ['127.0.0.1:${p + 1}', '127.0.0.1:${p + 2}']}\n`)
    await sleep(500); const before = g.fds(); const z = [...Array(100)].map(() => dial(p, Buffer.concat([hs('hole', 2), login()]))); const y = [...Array(50)].map(() => dial(p, Buffer.concat([hs('hole', 1), frame(0)]))); await until(() => g.fds() >= before + 250, 700); const mid = g.fds(); const u = g.cpu()
    z.forEach((c, i) => i & 1 ? c.destroy() : c.resetAndDestroy()); y.forEach(c => c.destroy()); await sleep(700); check('waiting for a silent server costs nothing', g.cpu() - u <= 60 + CPU, `${g.cpu() - u} ms`)
    check('clients that vanish while connecting are cleaned up', mid > before + 150 && await until(() => g.fds() <= before + SPARE, 6000), `${before} -> ${mid} -> ${g.fds()}`)
    const t = Date.now(); const k = await kick(p, Buffer.concat([hs('hole', 2), login()])); check('a silent server times out with the message', k.text && k.text.includes('Gone') && Date.now() - t < 3500, k)
    check('a silent server is skipped', await join(p, 'next') === 'ok'); ok.close()
  },
  async header () {
    const p = base + 400; const s = serve(p + 1, 's')
    const g = await start(p, NOQ + `  proxyProtocol: true\n  proxyProtocolTrustedProxies: [127.0.0.1]\n  lite:\n    enabled: true\n    routes:\n    - {host: '*', backend: 127.0.0.1:${p + 1}, proxyProtocol: true}\n`)
    const v1 = Buffer.from('PROXY TCP4 203.0.113.9 10.0.0.1 4321 25565\r\n'), v2 = proxyV2('203.0.113.7', 1234), hello = Buffer.concat([hs('x', 2), login()])
    const send = async (o, bytes, ...x) => { s.last = null; const c = dial(p, null, o); const d = Buffer.concat(x); if (bytes) for (const q of d) { c.write(Buffer.from([q])); await new Promise(setImmediate) } else c.write(d); await until(() => c.got.length || c.ended || c.gone, 3000); await sleep(20); const l = c.got.length ? s.last.pp : null; c.destroy(); return l && [l.src, l.sport, c.localPort] }
    for (const b of [0, 1]) {
      let r = await send({}, b, v1, hello); check('v1 ' + (b ? 'in bytes' : 'at once'), r && r[0] === '203.0.113.9' && r[1] === 4321, r)
      r = await send({}, b, v2, hello); check('v2 ' + (b ? 'in bytes' : 'at once'), r && r[0] === '203.0.113.7' && r[1] === 1234, r)
      r = await send({}, b, hello); check('no header ' + (b ? 'in bytes' : 'at once'), r && r[0] === '127.0.0.1', r)
      for (const [n, h] of [['v1', v1], ['v2', v2]]) check(`untrusted ${n} ${b ? 'in bytes' : 'at once'}`, await send({ from: '127.0.0.2' }, b, h, hello) === null)
      r = await send({ from: '127.0.0.2' }, b, hello); check('untrusted without a header', r && r[0] === '127.0.0.2', r)
    }
    let r = await send({}, 0, proxyV2('2001:db8::7', 99), hello); check('v2 with IPv6', r && r[0] === '20010db8000000000000000000000007' && r[1] === 99, r)
    r = await send({}, 0, proxyV2('9.9.9.9', 1, 0x20), hello); check('v2 LOCAL keeps the peer', r && r[0] === '127.0.0.1', r)
    r = await send({}, 0, Buffer.from('PROXY UNKNOWN\r\n'), hello); check('v1 UNKNOWN keeps the peer', r && r[0] === '127.0.0.1', r)
    for (const x of ['PROXY TCP4 nope\r\n', 'PROXY TCP4 1.2.3.4 1.2.3.4 1\r\n', 'PROXY ' + 'x'.repeat(200)]) check('a broken header closes', await send({}, 0, Buffer.from(x), hello) === null)
    const st = dial(p, Buffer.concat([v2, hs('x', 1), frame(0)])); await until(() => take(st.got)); check('header before a status', !!take(st.got)); st.destroy()
    check('the log names the real address', g.out.includes('203.0.113.7')); s.close()
  },
  async quota () {
    const p = base + 500; const s = serve(p + 1, 's'); const lite = `  lite:\n    enabled: true\n    routes:\n    - {host: '*', backend: 127.0.0.1:${p + 1}}\n`
    const burst = async (port, from, n, pre) => { const r = await Promise.all([...Array(n)].map(async () => { const c = dial(port, Buffer.concat([...(pre ? [pre] : []), hs('x', 2), login()]), { from }); await until(() => c.got.length || c.gone || c.ended, 3000); const k = c.got.length > 0; c.destroy(); return k })); return r.filter(Boolean).length }
    await start(p, `  quota: {connections: {ops: 1, burst: 5}}\n${lite}`)
    const [near, next, far] = await Promise.all([burst(p, '127.0.5.1', 6), burst(p, '127.0.5.77', 6), burst(p, '127.0.6.1', 4)]); check('connection quota, shared by a block', near + next === 5, [near, next]); check('another block is free', far === 4, far)
    await sleep(1100); const n = await burst(p, '127.0.5.1', 6); check('it refills', n >= 1 && n <= 3, n)
    const q = p + 2; await start(q, `  proxyProtocol: true\n  quota: {connections: {ops: 1, burst: 3}}\n${lite}`)
    check('the quota counts the address in the header', await burst(q, undefined, 8, proxyV2('203.0.113.7', 1)) === 3); check('another player behind the same proxy', await burst(q, undefined, 3, proxyV2('198.51.100.1', 1)) === 3)
    const l = p + 3; const g = await start(l, `  quota: {connections: {enabled: false}, logins: {ops: 0.01, burst: 3}}\n  servers: {s: 127.0.0.1:${DEAD}}\n  try: [s]\n`)
    const k = []; for (let i = 0; i < 5; i++) k.push((await kick(l, Buffer.concat([hs('x', 2), login('Player' + i)]))).text)
    check('login quota', k.filter(x => x && x.includes('too fast')).length === 2 && !k.slice(0, 3).some(x => x && x.includes('too fast')), k); check('pings are not logins', !!await status(l, 'x')); check('it is logged', g.out.includes('logs in too often')); s.close()
  },
  async limiter () {
    const p = base + 600; const junk = frame(2, vi(1), Buffer.from([0]))
    const go = async (port, n, body = junk, ms = 1200) => { const c = dial(port, hs('x', 2, 763)); c.write(Buffer.concat(Array(n).fill(body))); const e = await until(() => c.gone || c.ended, ms); c.destroy(); return !!e }
    const none = '  servers: {}\n' + NOQ
    const g = await start(p, none); check('3400 packets are fine by default', !await go(p, 3400)); check('3600 are not', await go(p, 3600)); check('it is logged', g.out.includes('too many packets'))
    await start(p + 1, none + '  packetLimiter: {interval: 1s, packetsPerSecond: -1, bytesPerSecond: 2000}\n'); const fat = frame(2, vi(1), Buffer.alloc(500, 1)); check('bytes within the limit', !await go(p + 1, 3, fat)); check('bytes over the limit', await go(p + 1, 6, fat))
    await start(p + 2, none + '  packetLimiter: {interval: 0s}\n'); check('limiter off', !await go(p + 2, 9000))
    const c = dial(p + 1, hs('x', 2, 763)); for (let i = 0; i < 14 && !c.gone; i++) { c.write(fat); await sleep(400) } check('a steady stream goes on', !c.gone && !c.ended); c.destroy()
  },
  async classic () {
    const p = base + 700; const J = frame(1, Buffer.from([0, 0, 0, 1, 0, 0, 0, 5]), str('default'), Buffer.from([0])); const fat = frame(0x21, Buffer.alloc(200000, 7))
    const mk = (port, how) => serve(port, 'cl', (c, h, rest) => { c.write(Buffer.concat([frame(2, str('00000000-0000-3000-8000-000000000001'), str('Tester')), J])); how(c, h, rest) })
    const flood = c => { c.on('data', () => {}); const f = () => { while (c.write(fat)); }; c.on('drain', f); f() }; const deaf = c => c.pause(); const calm = c => { c.on('data', () => {}); c.on('end', () => c.end()) }
    const s = [mk(p + 1, flood), mk(p + 2, deaf), mk(p + 3, calm)]
    const conf = (n, t, more = '') => `${NOQ}  writeTimeout: ${t}\n  compression: {threshold: -1}\n  servers: {s: 127.0.0.1:${p + n}, c: 127.0.0.1:${p + 3}}\n  try: [s, c]\n  readTimeout: 20s\n${more}`
    const g = await start(p, conf(1, '1s', '  proxyProtocolBackend: true\n')), off = await start(p + 10, conf(1, 0)), d = await start(p + 20, conf(2, '1s')), neg = await start(p + 30, conf(2, '-1s'))
    const enter = async (port, quiet) => { const n = s[0].logins ?? 0; const c = dial(port, Buffer.concat([hs('x', 2), login()]), { quiet }); if (quiet) { await until(() => s[0].logins > n); await sleep(150); c.pause() } else await until(() => c.got.length > 60); return c }
    const c1 = await enter(p, 1), c2 = await enter(p + 10, 1); check('no PROXY header unless asked for', s[0].logins === 2 && !s[0].last.pp)
    const c0 = dial(p, Buffer.concat([hs('x', 2), login('Other')])); await until(() => c0.got.length > 60); check('proxyProtocolBackend', s[0].last.pp && s[0].last.pp.src === '127.0.0.1' && s[0].last.pp.sport === portOf(c0), s[0].last); c0.destroy()
    const c3 = await enter(p + 20), c4 = await enter(p + 30); const up = frame(0x12, Buffer.alloc(30000, 1)); for (const c of [c3, c4]) c.write(Buffer.concat(Array(400).fill(up)))
    const t = Date.now(); await until(() => /stopped reading[^]*Tester left/.test(g.out), WINDOWS ? 9000 : 6000); const took = Date.now() - t
    check('a client that stops reading is closed', /Tester left/.test(g.out) && took < (WINDOWS ? 8000 : 4500), `${took} ms ${g.out.slice(-300)}`)
    check('a server that stops reading is left', await until(() => s[2].logins === 1, 5000), d.out.slice(-400)); check('and the player stays', !c3.gone && !c3.ended, d.out.slice(-600))
    check('0 turns it off', !/Tester left/.test(off.out), off.out.slice(-300)); check('so does a negative one', s[2].logins === 1 && !/Tester left/.test(neg.out), neg.out.slice(-300))
    const u = off.cpu() + neg.cpu(); await sleep(1000); check('stalled connections cost no CPU', off.cpu() + neg.cpu() - u <= 40 + CPU, `${off.cpu() + neg.cpu() - u} ms`)
    ;[c1, c2, c3, c4].forEach(c => c.destroy()); s.forEach(x => { x.live.forEach(c => c.destroy()); x.close() })
  },
  async evil () {
    // Whatever comes in, the gate must stay up: `start` reports a gate that ends
    const p = base + 900; const s = serve(p + 1, 's'); const rnd = n => crypto.randomBytes(n); const pick = x => x[crypto.randomInt(x.length)]
    const route = (h, b, more) => `    - {host: ${h}, backend: ${b}, cachePingTTL: -1, tcpShieldRealIP: true, modifyVirtualHost: true${more}}\n`
    const g = await start(p, NOQ + `  proxyProtocol: true\n  lite:\n    enabled: true\n    noBackendMessage: down\n    routes:\n` + route("'?x*'", `'$1$2:${p + 1}'`, '') + route("'*:*'", "'[$1]:$2'", '') + route("'*'", `localhost:${p + 1}`, ', proxyProtocol: true'))
    await join(p, '\u0130\u212a.Test'); check('a host whose lower case is longer', s.last && s.last.host === 'localhost', s.last)
    await join(p, ''); check('an empty host is rewritten as well', s.last.host === 'localhost', s.last)
    const bits = ['\u0130', '\u212a', '.', '..', '\0', '///', '?', '?_o=', 'x', ':', '[', ']', '1', '$1', 'FML2', '\u00df', '\ud83d\ude00', '', '-1', '65536']
    const some = () => { switch (crypto.randomInt(6)) {
      case 0: return rnd(crypto.randomInt(1, 300))
      case 1: return Buffer.concat([pick([Buffer.from('PROXY '), V2, V2.subarray(0, 9)]), rnd(crypto.randomInt(60))])
      case 2: { const d = Buffer.concat([hs('x', 2), login()]); d[crypto.randomInt(d.length)] = crypto.randomInt(256); return d }
      case 3: return Buffer.concat([proxyV2('1.2.3.4', 5), frame(crypto.randomInt(4), rnd(crypto.randomInt(20)))])
      default: return Buffer.concat([hs([...Array(crypto.randomInt(1, 9))].map(() => pick(bits)).join(''), crypto.randomInt(1, 4), pick([47, 0, -1, 776, 2 ** 31])), pick([login(), frame(0), Buffer.alloc(0)])]) } }
    for (let i = 0; i < 25; i++) await Promise.all([...Array(40)].map(async () => { const c = dial(p, some()); await sleep(crypto.randomInt(30)); if (!c.gone) c.write(rnd(3)); await sleep(5); pick([() => c.destroy(), () => c.resetAndDestroy(), () => c.end()])(); await sleep(5); c.destroy() }))
    check('1000 odd connections later it still works', !!await join(p, 'fine.test')); s.close()
  },
  async play () {
    const mc = require('minecraft-protocol'); const vs = ['1.8.8', '1.16.5', '26.1']; const ports = vs.map((_, i) => base + 801 + i)
    await start(base + 800, NOQ + '  lite:\n    enabled: true\n    routes:\n' + vs.map((v, i) => `    - {host: 'v${i}.*', backend: '127.0.0.1:${ports[i]}'}\n`).join(''))
    await Promise.all(vs.map(async (version, i) => {
      const data = require('minecraft-data')(version); const said = []
      const s = mc.createServer({ 'online-mode': false, port: ports[i], host: '127.0.0.1', version, registryCodec: data.registryCodec || data.loginPacket?.dimensionCodec, motd: 'real ' + version, hideErrors: true })
      s.on('playerJoin', c => { c.write('login', { gameMode: 0, dimension: 0, difficulty: 1, levelType: 'default', ...data.loginPacket, enforceSecureChat: false, entityId: 77, hashedSeed: [0, 0], maxPlayers: 5, viewDistance: 10, reducedDebugInfo: false, enableRespawnScreen: true, isDebug: false, isFlat: false }); const h = d => said.push(d.message); c.on('chat', h); c.on('chat_message', h) })
      await new Promise(resolve => s.on('listening', resolve)); const st = await status(base + 800, `v${i}.test`, { proto: data.version.version }); check(`status ${version}`, st && JSON.stringify(st).includes('real ' + version) && st.version.protocol === data.version.version && st.pong, st)
      const c = mc.createClient({ host: '127.0.0.1', port: base + 800, version, username: 'Lite' + i, auth: 'offline', fakeHost: `v${i}.test`, hideErrors: true }); let id; c.on('login', q => { id = q.entityId }); c.on('error', e => { id = id || e.message })
      await until(() => id); check(`login ${version}`, id === 77, id); await sleep(150); if (id === 77) c.chat('hello ' + version); check(`play ${version}`, await until(() => said.includes('hello ' + version)), said); let gone; c.on('end', () => { gone = 1 }); c.end(); await until(() => gone); check(`leave ${version}`, await until(() => !Object.keys(s.clients).length)); s.close()
    }))
  }
}
process.on('exit', () => { kids.forEach(k => k.kill('SIGKILL')); fs.rmSync(dir, { recursive: true, force: true }) })
setTimeout(() => { check('done in time', false); process.exit(1) }, WINDOWS ? 390000 : process.platform === 'linux' ? 75000 : 150000) // Windows needs 2 s to find a port closed
const run = async ([n, f]) => { const t = Date.now(); try { await f() } catch (e) { check(n, false, e.stack) } if (process.env.V) console.log(`-- ${n} ${Date.now() - t} ms`) }
const chosen = Object.entries(parts).filter(([n]) => !only.length || only.includes(n))
// Measuring on Windows holds everything up, so one part follows the other there.
;(WINDOWS ? chosen.reduce((before, part) => before.then(() => run(part)), Promise.resolve()) : Promise.all(chosen.map(run)))
  .then(() => { console.log(`${bad ? 'FAIL' : 'PASS'} lite: ${good} checks passed, ${bad} failed`); process.exit(bad ? 1 : 0) })
