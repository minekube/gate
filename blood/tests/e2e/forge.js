// node forge.js GATE BASEPORT : scripted Forge clients and servers (no real Forge) that replay FML handshakes
const mc = require('minecraft-protocol'); const net = require('net'); const nbt = require('prismarine-nbt'); const fs = require('fs'); const { spawn } = require('child_process')
const [gate, base0] = [process.argv[2], +process.argv[3]]
const FML = 'FML|HS', WRAP = 'fml:loginwrapper', b = (...x) => Buffer.from(x), sleep = ms => new Promise(r => setTimeout(r, ms))
const str = s => Buffer.concat([b(s.length), Buffer.from(s)])
const MODS = Buffer.concat([b(2, 2), str('fml'), str('8.0'), str('ae2'), str('1.2')])
let port = base0
async function world (name, version, mode, extra, body) {
  const base = port; port += 10
  const dir = `${__dirname}/run/forge-${base}`; fs.mkdirSync(dir, { recursive: true })
  const log = [], open = []; let out = ''
  const say = (...x) => log.push(x.join(' '))
  const need = (ok, what) => { if (!ok) throw new Error(what); say('ok', what) }
  const until = async (what, f, ms = 6000) => { for (const end = Date.now() + ms; !f();) { if (Date.now() > end) throw new Error('timeout: ' + what); await sleep(10) } say('ok', what) }
  fs.writeFileSync(`${dir}/config.yml`, `config:
  bind: 127.0.0.1:${base}
  onlineMode: false
  forceKeyAuthentication: false
  quota: {connections: {enabled: false}, logins: {enabled: false}}
  servers: {a: 127.0.0.1:${base + 1}, b: 127.0.0.1:${base + 2}, c: 127.0.0.1:${base + 3}, d: 127.0.0.1:${base + 4}}
  try: [a, b]
  forwarding: {mode: ${mode}, velocitySecret: s3cret}
${extra || ''}`)
  const proc = spawn(gate, [`${dir}/config.yml`]); proc.stderr.on('data', d => { out += d })
  let good = false
  try {
    await until('gate up', () => out.includes('listening'))
    await body({ base, say, need, until, open, data: require('minecraft-data')(version), version, out: () => out })
    console.log(`PASS ${name} ${version} ${mode}`); good = true
  } catch (e) { console.log(`FAIL ${name} ${version} ${mode}: ${e.message}\n   ${log.slice(-25).join('\n   ')}\n   gate: ${out.trim().split('\n').slice(-6).join('\n   gate: ')}`) }
  proc.kill('SIGKILL'); for (const o of open) { try { o.end ? o.end() : o.close() } catch {} } fs.rmSync(dir, { recursive: true, force: true })
  return good
}
// A server that does its own login: `play(c)` runs in the play state and must call c.join().
function server (t, n, dim, { login, play, ping, compress } = {}) {
  const s = new mc.Server(t.data.version.minecraftVersion, undefined, true); t.open.push(s)
  Object.assign(s, { got: [], conns: 0, hosts: [], in: 0 }); s.on('error', e => t.say(n, e.message))
  s.on('connection', c => {
    s.conns++; c.on('error', e => t.say(n, 'conn', e.message))
    c.once('set_protocol', p => { s.hosts.push(p.serverHost); c.state = p.nextState === 1 ? 'status' : 'login' })
    c.once('ping_start', () => { if (ping) c.write('server_info', { response: JSON.stringify(ping) }) })
    c.on('custom_payload', p => { s.got.push([p.channel, p.data.toString('hex')]); c.emit('fml', p) })
    c.on('login_plugin_response', p => c.emit('answer:' + p.messageId, p))
    c.ask = (id, channel, data) => new Promise(resolve => { c.once('answer:' + id, resolve); c.write('login_plugin_request', { messageId: id, channel, data }) })
    c.fml = data => c.write('custom_payload', { channel: FML, data })
    c.expect = first => new Promise(resolve => { const h = p => { if (p.channel === FML && p.data[0] === first) { c.off('fml', h); resolve(p.data) } }; c.on('fml', h) })
    c.join = () => { s.in++; s.last = c; c.write('login', { gameMode: 0, dimension: dim, difficulty: 1, levelType: 'default', ...t.data.loginPacket, ...(typeof dim === 'number' && t.data.version.version < 735 ? { dimension: dim } : {}), enforceSecureChat: false, entityId: n.charCodeAt(0), hashedSeed: [0, 0], maxPlayers: 5, viewDistance: 10 }) }
    c.once('login_start', async p => {
      if (login && await login(c) === false) return
      if (t.data.version.version >= 47) { c.write('compress', { threshold: 64 }); c.compressionThreshold = 64 }
      c.write('success', { uuid: '00000000-0000-3000-8000-000000000001', username: p.username, properties: [] })
      if (t.data.version.version >= 764) {
        c.once('login_acknowledged', async () => { c.state = 'configuration'; await play(c) })
      } else { c.state = 'play'; if (play) await play(c); else c.join() }
    })
  })
  s.listen(t.base + 1 + 'abcd'.indexOf(n), '127.0.0.1')
  return s
}
function client (t, tag) {
  const c = mc.createClient({ host: '127.0.0.1', port: t.base, version: t.version, username: 'Modded', auth: 'offline', hideErrors: true, fakeHost: '127.0.0.1' + tag })
  t.open.push(c); c.ev = []; c.on('error', e => t.say('client', e.message)); c.on('end', () => { c.gone = true })
  c.on('login', p => c.ev.push('join ' + String.fromCharCode(p.entityId))); c.on('respawn', p => c.ev.push('respawn ' + p.dimension)); c.on('success', () => c.ev.push('success'))
  c.on('disconnect', p => c.ev.push('kick ' + JSON.stringify(p))); c.on('kick_disconnect', p => c.ev.push('kick ' + JSON.stringify(p)))
  return c
}
// The server side of the 1.7.10 to 1.12.2 handshake, in FML's own order.
const fmlServer = (t, reject) => async c => {
  c.write('custom_payload', { channel: 'REGISTER', data: Buffer.from('FML|HS\0FML\0FML|MP\0FORGE') })
  const mods = c.expect(2); c.fml(b(0, 2)); await mods
  c.fml(MODS); await c.expect(0xff)
  if (reject) { c.write('kick_disconnect', { reason: '{"text":"Mod rejections"}' }); return c.end() }
  const a = c.expect(0xff); c.fml(Buffer.concat([b(3, 1), Buffer.alloc(20000, 5)])); c.fml(b(3, 0, 7)); await a
  const d = c.expect(0xff); c.fml(b(0xff, 2)); await d
  c.fml(b(0xff, 3)); c.join()
}
// And the client's.
function fmlClient (c) {
  let acks = 0
  c.on('custom_payload', p => {
    if (p.channel !== FML) return
    const k = p.data[0]; c.ev.push('fml ' + (k === 0xff ? 'ack' : k === 0xfe ? 'reset' : k))
    const send = data => c.write('custom_payload', { channel: FML, data })
    if (k === 0xfe) acks = 0
    else if (k === 0) { c.write('custom_payload', { channel: 'REGISTER', data: Buffer.from('FML|HS\0ae2') }); send(b(1, 2)); send(MODS) } else if (k === 2) send(b(0xff, 2))
    else if (k === 3) { if (p.data[1] === 0) send(b(0xff, 3)) } else if (k === 0xff) send(b(0xff, acks++ ? 5 : 4))
  })
}
const HANDSHAKE = ['fml 0', 'fml 2', 'fml 3', 'fml 3', 'fml ack', 'fml ack'].join()
const SENT = ['01', '02', 'ff02', 'ff03', 'ff04', 'ff05']
const legacy = (version, marker) => world('legacy handshake', version, 'legacy', '', async t => {
  const a = server(t, 'a', 0, { play: fmlServer(t) }), v = server(t, 'b', 0), f = server(t, 'c', -1, { play: fmlServer(t) }); server(t, 'd', 0, { play: fmlServer(t, true) })
  const c = client(t, marker); fmlClient(c)
  const fml = s => s.got.filter(g => g[0] === FML).map(g => g[1].startsWith('ff') ? g[1] : g[1].slice(0, 2)).join()
  const move = async (to, s) => { c.ev.length = 0; const n = s.in; s.got.length = 0; c.chat('/server ' + to); await until2(t, 'join ' + to, () => s.in > n && c.ev.includes('join ' + to)); await sleep(150) }
  await t.until('first join', () => c.ev.includes('join a')); await sleep(150)
  t.need(c.ev.join() === `success,${HANDSHAKE},join a`, 'whole handshake before the join: ' + c.ev)
  t.need(fml(a) === SENT.join(), 'server got ' + fml(a))
  t.need(a.got.some(g => g[1] === MODS.toString('hex')), 'mod list unchanged')
  t.need(a.got.findIndex(g => g[0] === 'REGISTER') < a.got.findIndex(g => g[0] === FML), 'channels first')
  if (marker) t.need(a.hosts[0].includes('"extraData"') && a.hosts[0].includes('"forgeClient"'), 'marker in ' + a.hosts[0])
  c.write('custom_payload', { channel: 'ae2', data: b(9) }); await t.until('mod message', () => a.got.some(g => g[0] === 'ae2'))
  a.got.length = 0; await move('c', f)
  t.need(c.ev.join().startsWith(`fml reset,${HANDSHAKE},join c`), 'reset, then a new handshake: ' + c.ev)
  t.need(c.ev.slice(8).join() === (marker ? 'respawn 0,respawn -1' : 'respawn -1'), 'respawns ' + c.ev.slice(8))
  t.need(fml(f) === SENT.join() && fml(a) === '', 'only the new server heard it')
  await move('b', v)
  t.need(!c.ev.join().includes('fml') && fml(v) === '', 'no reset for a vanilla server: ' + c.ev)
  await move('a', a)
  t.need(c.ev.join().startsWith(`fml reset,${HANDSHAKE},join a`), 'reset after a vanilla server')
  c.chat('/server d'); await t.until('kick', () => c.gone && c.ev.some(e => /kick.*Mod rejections/.test(e)))
})
const until2 = (t, w, f) => t.until(w, f)
const vanilla = version => world('vanilla client', version, 'legacy', '', async t => {
  server(t, 'a', 0); const v = server(t, 'b', 0); const c = client(t, '')
  await t.until('join', () => c.ev.includes('join a')); c.chat('/server b'); await t.until('switch', () => v.in === 1 && c.ev.includes('join b')); await sleep(100)
  t.need(!c.ev.join().includes('fml') && c.ev.filter(e => e.startsWith('respawn')).length === 1, 'plain switch ' + c.ev)
})
const modern = (version, mark, mode) => world('login questions', version, mode, '', async t => {
  let ask = []; const open = []
  const login = (extra, reject) => async c => {
    const got = []
    if (mode === 'velocity') await c.ask(77, 'velocity:player_info', b())
    c.ask(4, WRAP, b(4, 1, 2)).then(() => { open.push(1) })
    for (const id of [5, 6, 900, ...(extra ? [901] : [])]) got.push(await c.ask(id, WRAP, b(id & 255, 1, 2)))
    got.push(await c.ask(33, 'other:thing', b(1)))
    ask.push(got.map(g => g.data ? g.data.toString('hex') : '-').join())
    if (reject) { c.write('disconnect', { reason: '{"text":"wrong mods"}' }); c.end(); return false }
  }
  server(t, 'a', 0, { login: login(false, true) }); const m = server(t, 'b', 0, { login: login(false) }), n = server(t, 'c', 0, { login: login(true) }), v = server(t, 'd', 0, mode === 'velocity' ? { login: async c => { await c.ask(1, 'velocity:player_info', b()) } } : {})
  const c = client(t, `\0${mark}\0`); c.on('declare_commands', p => { c.tree = p.nodes })
  // `/x <y>` with a type as CrossStitch wraps it for proxies.
  const type = t.data.version.version >= 759 ? b(0x80, 0xfe, 0xff, 0xff, 0x0f, 5, 1, 2) : Buffer.concat([str('crossstitch:mod_argument'), str('brigadier:string'), b(1, 2)])
  const id = { '1.13.2': 17, '1.16.5': 16, '1.18.2': 18, '1.20.1': 16 }[version]
  const wrapped = s => { c.tree = null; s.last.writeRaw(Buffer.concat([b(id, 3, 0, 1, 1, 1, 1, 2), str('x'), b(6, 0), str('y'), type, b(0)])) }
  c.removeAllListeners('login_plugin_request'); let k = 0; const ids = []
  c.on('login_plugin_request', p => { c.ev.push('ask'); ids.push(p.messageId); if (p.data[0] !== 4) c.write('login_plugin_response', { messageId: p.messageId, data: b(0xaa, p.data[0], ++k) }) })
  await t.until('join b', () => c.ev.includes('join b'))
  t.need(c.ev.join() === 'ask,ask,ask,ask,ask,ask,ask,ask,success,join b', 'questions before the login success: ' + c.ev)
  t.need(new Set(ids).size === 8, 'own ids ' + ids)
  t.need(ask.join(' ') === 'aa0501,aa0602,aa8403,- aa0504,aa0605,aa8406,-', 'answers ' + ask.join(' '))
  t.need(mode === 'velocity' ? m.hosts[0] === `127.0.0.1\0${mark}\0` : m.hosts[0].includes(`"\\u0001${mark}"`), 'marker in ' + JSON.stringify(m.hosts[0]))
  wrapped(m); await t.until('unwrapped command tree', () => c.tree?.some(n => n.extraNodeData?.parser === 'brigadier:string' && n.extraNodeData.properties === 'GREEDY_PHRASE' && n.extraNodeData.name === 'y'))
  ask = []; c.ev.length = 0; c.chat('/server c'); await t.until('switch', () => c.ev.includes('join c') && n.in === 1)
  t.need(ask.join() === 'aa0504,aa0605,aa8406,-,-', 'answers repeated ' + ask)
  t.need(!c.ev.includes('ask') && !open.length, 'client not asked again, nor a question answered that it left open')
  c.chat('/server d'); await t.until('vanilla', () => v.in === 1 && c.ev.includes('join d'))
  ask = []; c.chat('/server b'); await t.until('back', () => m.in === 2); t.need(ask.join() === 'aa0504,aa0605,aa8406,-', 'and once more ' + ask)
})
// Since 26.4 the marker is one of the client's query properties. The proxy treats the host the same in all versions.
const forge2 = (version, mark = '\0FORGE') => world('configuration ' + JSON.stringify(mark), version, 'velocity', '', async t => {
  const opts = { login: async c => { await c.ask(1, 'velocity:player_info', b()) }, play: async c => {
    const r = new Promise(resolve => c.once('fml', resolve)); c.write('custom_payload', { channel: 'forge:handshake', data: b(1, 2, 3) }); c.reply = (await r).data.toString('hex')
    c.write('registry_data', { codec: t.data.registryCodec || t.data.loginPacket.dimensionCodec }); c.write('finish_configuration', {})
    c.once('finish_configuration', () => { c.state = 'play'; c.join() })
  } }
  const a = server(t, 'a', 0, opts), f = server(t, 'b', 0, opts); const c = client(t, mark); let n = 0
  c.on('custom_payload', p => { if (p.channel === 'forge:handshake') c.write('custom_payload', { channel: p.channel, data: b(7, ++n) }) })
  await t.until('join a', () => a.in === 1 && c.ev.includes('join a')); t.need(a.last.reply === '0701' && a.hosts[0] === '127.0.0.1' + mark, 'reply and marker')
  await sleep(100); c.chat('/server b'); await t.until('join b', () => f.in === 1 && c.ev.includes('join b')); t.need(f.last.reply === '0702', 'asked again while configuring')
})
const status = (key, where) => world('announceForge ' + where, '1.12.2', 'legacy', key, async t => {
  const get = async host => { const r = await new Promise((resolve, reject) => { const s = net.connect(t.base, '127.0.0.1'); let d = Buffer.alloc(0); const h = Buffer.from(host); const hs = Buffer.concat([b(0, 0xd4, 2), b(h.length), h, b(1, 1, 1)]); s.write(Buffer.concat([b(hs.length), hs, b(1, 0), b(9, 1, 0, 0, 0, 0, 0, 0, 0, 5)])); s.on('data', x => { d = Buffer.concat([d, x]) }); s.on('end', () => resolve(d)); s.on('error', reject) }); const text = r.toString('latin1'); if (!r.subarray(-10).equals(b(9, 1, 0, 0, 0, 0, 0, 0, 0, 5))) throw new Error('no pong'); return JSON.parse(text.slice(text.indexOf('{'), text.lastIndexOf('}') + 1)) }
  let r = await get('x'); t.need(JSON.stringify(r.modinfo) === '{"type":"FML","modList":[]}', 'empty list with no server')
  await sleep(10200)
  const list = { type: 'FML', modList: [{ modid: 'ae2', version: '1' }] }
  const hang = net.createServer(s => { hang.n = (hang.n || 0) + 1; s.on('error', () => {}) }).listen(t.base + 1, '127.0.0.1'); t.open.push({ close: () => hang.close() })
  const f = server(t, 'b', 0, { ping: { version: { name: 'x', protocol: 340 }, modinfo: list } }), g = server(t, 'c', 0, { ping: { forgeData: { fmlNetworkVersion: 3, d: 'x' } } })
  const t0 = Date.now(); r = await get('x'); t.need(JSON.stringify(r.modinfo) === JSON.stringify(list) && r.description, 'mods past a hanging server in ' + (Date.now() - t0) + ' ms')
  t.need(Date.now() - t0 < 2600, 'in time'); await get('y'); t.need(f.conns === 1 && hang.n === 1, 'answer reused')
  r = await get('mods.example'); t.need(r.forgeData?.d === 'x' && r.modinfo.modList.length === 0 && g.hosts[0] === 'mods.example', 'forced host asks its own server')
})
const header = () => world('announceForge with a PROXY header', '1.12.2', 'legacy', '  proxyProtocolBackend: true\n  status: {announceForge: true}\n', async t => {
  let first; const s = net.createServer(c => { c.on('error', () => {}); c.once('data', d => { first = d.toString('latin1'); c.destroy() }) }).listen(t.base + 1, '127.0.0.1'); t.open.push({ close: () => s.close() })
  await mc.ping({ host: '127.0.0.1', port: t.base, version: t.version }); t.need(/^PROXY TCP4 127\.0\.0\.1 127\.0\.0\.1 |^\r\n\r\n\0\r\nQUIT\n/.test(first), 'header first: ' + JSON.stringify(first))
})
const off = () => world('announceForge off', '1.12.2', 'legacy', '', async t => { const a = server(t, 'a', 0, { ping: {} }); const r = await mc.ping({ host: '127.0.0.1', port: t.base, version: t.version }); t.need(!('modinfo' in r) && a.conns === 0, 'nothing asked') })
const FH = '  forcedHosts: {mods.example: [c]}\n'
const T = '\0FML\0'
Promise.all([legacy('1.7', ''), legacy('1.8.8', T), legacy('1.12.2', T), vanilla('1.7'), vanilla('1.12.2'),
  modern('1.13.2', 'FML2', 'legacy'), modern('1.16.5', 'FML2', 'velocity'), modern('1.18.2', 'FML3', 'legacy'), modern('1.20.1', 'FML3', 'velocity'), forge2('1.20.4'), forge2('1.20.4', '?_o=127.0.0.1%3A25565&FORGE=0'),
  status(FH + '  status: {announceForge: true}\n', 'in status'), status(FH + '  announceForge: true\n', 'at the top'), header(), off()])
  .then(r => { console.log(`${r.filter(x => x).length} of ${r.length} passed`); process.exit(r.every(x => x) ? 0 : 1) })
